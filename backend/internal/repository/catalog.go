package repository

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ahmadhasan/ai-career-compass/backend/internal/model"
)

// CatalogRepository membaca lowongan untuk pengguna: menu lowongan, detail, dan lowongan dari tempel link.
type CatalogRepository struct {
	db *pgxpool.Pool
}

func NewCatalogRepository(db *pgxpool.Pool) *CatalogRepository {
	return &CatalogRepository{db: db}
}

// MaxCatalogCandidates: batas lowongan yang dinilai per permintaan daftar. Skor kecocokan dihitung di Go
// untuk semua kandidat agar bisa diurutkan, jadi daftar dibatasi; cukup untuk ratusan lowongan aktif.
const MaxCatalogCandidates = 1000

const summaryCols = `
	j.id, j.title, j.company, j.location, j.level, j.work_type, j.source_name, j.source_url,
	j.posted_date, j.collected_at, j.origin, j.visibility, j.text_completeness, j.listing_status,
	j.extraction_status, r.id, r.name, r.slug, j.last_verified_at`

// skillsJSON: skill lowongan sebagai array JSON; evidence hanya disertakan jika withEvidence.
func skillsJSON(withEvidence bool) string {
	evidence := ""
	if withEvidence {
		evidence = `, 'evidence', js.evidence`
	}
	return `coalesce((
		SELECT json_agg(json_build_object('skill_id', s.id, 'name', s.name, 'slug', s.slug, 'category', s.category,
		                                  'requirement_type', js.requirement_type` + evidence + `) ORDER BY s.name)
		FROM job_skills js JOIN skills s ON s.id = js.skill_id WHERE js.job_id = j.id), '[]')`
}

// VisiblePublic: lowongan publik yang boleh tampil di menu (F-JL-6).
const visiblePublic = `j.visibility = 'public' AND j.extraction_status = 'done'
	AND j.text_completeness = 'full' AND j.listing_status = 'active'`

func scanSummary(row pgx.Row, s *model.JobSummary, extra ...any) error {
	var (
		roleID             *int16
		roleName, roleSlug *string
	)
	dest := []any{&s.ID, &s.Title, &s.Company, &s.Location, &s.Level, &s.WorkType, &s.SourceName, &s.SourceURL,
		&s.PostedDate, &s.CollectedAt, &s.Origin, &s.Visibility, &s.TextCompleteness, &s.ListingStatus,
		&s.ExtractionStatus, &roleID, &roleName, &roleSlug, &s.LastVerifiedAt}
	if err := row.Scan(append(dest, extra...)...); err != nil {
		return err
	}
	if roleID != nil {
		s.Role = &model.Role{ID: *roleID, Name: *roleName, Slug: *roleSlug}
	}
	return nil
}

// CatalogJob: lowongan beserta skill-nya, bahan perhitungan skor di service.
type CatalogJob struct {
	model.JobSummary
	Skills []model.JobSkillRef
}

// likePattern meloloskan karakter wildcard ILIKE dari input pengguna.
func likePattern(s string) string {
	s = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
	return "%" + s + "%"
}

func optionalLike(s string) *string {
	if s = strings.TrimSpace(s); s == "" {
		return nil
	}
	p := likePattern(s)
	return &p
}

// List: lowongan publik yang lolos filter, terbaru dulu, maksimal MaxCatalogCandidates.
func (r *CatalogRepository) List(ctx context.Context, f model.JobFilter) ([]CatalogJob, error) {
	var skill *string
	if f.SkillSlug != "" {
		skill = &f.SkillSlug
	}
	rows, err := r.db.Query(ctx, `
		SELECT`+summaryCols+`, `+skillsJSON(false)+`
		FROM job_postings j LEFT JOIN roles r ON r.id = j.role_id
		WHERE `+visiblePublic+`
		  AND ($1::text IS NULL OR j.title ILIKE $1 OR j.company ILIKE $1 OR j.raw_text ILIKE $1)
		  AND ($2::text IS NULL OR j.location ILIKE $2)
		  AND ($3::text IS NULL OR j.work_type = $3)
		  AND ($4::text IS NULL OR j.level = $4)
		  AND ($5::text IS NULL OR EXISTS (
		        SELECT 1 FROM job_skills js JOIN skills s ON s.id = js.skill_id WHERE js.job_id = j.id AND s.slug = $5))
		  AND ($6::text IS NULL OR j.source_name ILIKE $6)
		ORDER BY coalesce(j.posted_date, j.collected_at) DESC, j.created_at DESC
		LIMIT $7`,
		optionalLike(f.Q), optionalLike(f.Location), f.WorkType, f.Level, skill, optionalLike(f.SourceName),
		MaxCatalogCandidates)
	if err != nil {
		return nil, err
	}
	return collectCatalog(rows)
}

// Mine: lowongan pribadi milik sesi, terbaru dulu.
func (r *CatalogRepository) Mine(ctx context.Context, sessionID uuid.UUID) ([]CatalogJob, error) {
	rows, err := r.db.Query(ctx, `
		SELECT`+summaryCols+`, `+skillsJSON(false)+`
		FROM job_postings j LEFT JOIN roles r ON r.id = j.role_id
		WHERE j.visibility = 'private' AND j.submitted_by_session_id = $1
		ORDER BY j.created_at DESC
		LIMIT 200`, sessionID)
	if err != nil {
		return nil, err
	}
	return collectCatalog(rows)
}

func collectCatalog(rows pgx.Rows) ([]CatalogJob, error) {
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (CatalogJob, error) {
		var j CatalogJob
		err := scanSummary(row, &j.JobSummary, &j.Skills)
		return j, err
	})
}

// CatalogDetail: lowongan lengkap beserta pemiliknya (untuk cek akses lowongan pribadi).
type CatalogDetail struct {
	model.JobSummary
	RawText         string
	ExtractionError *string
	SubmittedBy     *uuid.UUID
	Skills          []model.JobSkillRef
}

func (r *CatalogRepository) Get(ctx context.Context, id uuid.UUID) (*CatalogDetail, error) {
	var d CatalogDetail
	err := scanSummary(r.db.QueryRow(ctx, `
		SELECT`+summaryCols+`, j.raw_text, j.extraction_error, j.submitted_by_session_id, `+skillsJSON(true)+`
		FROM job_postings j LEFT JOIN roles r ON r.id = j.role_id
		WHERE j.id = $1`, id), &d.JobSummary, &d.RawText, &d.ExtractionError, &d.SubmittedBy, &d.Skills)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}

// Similar: lowongan publik aktif dengan set skill paling mirip (indeks Jaccard).
func (r *CatalogRepository) Similar(ctx context.Context, id uuid.UUID, limit int) ([]model.SimilarJob, error) {
	rows, err := r.db.Query(ctx, `
		WITH target AS (SELECT skill_id FROM job_skills WHERE job_id = $1),
		     n AS (SELECT count(*) AS total FROM target),
		     candidates AS (
		         SELECT js.job_id,
		                count(*) FILTER (WHERE js.skill_id IN (SELECT skill_id FROM target)) AS shared,
		                count(*) AS total
		         FROM job_skills js
		         JOIN job_postings j ON j.id = js.job_id
		         WHERE js.job_id <> $1 AND `+visiblePublic+`
		         GROUP BY js.job_id)
		SELECT j.id, j.title, j.company, j.location, j.level, c.shared::int,
		       round(c.shared::numeric / (c.total + n.total - c.shared), 3)::float8
		FROM candidates c CROSS JOIN n JOIN job_postings j ON j.id = c.job_id
		WHERE c.shared > 0
		ORDER BY 7 DESC, c.shared DESC, j.collected_at DESC
		LIMIT $2`, id, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[model.SimilarJob])
}

// FindByURL mencari lowongan dengan canonical_url sama: lowongan publik dulu, lalu lowongan pribadi sesi ini.
func (r *CatalogRepository) FindByURL(ctx context.Context, canonical string, sessionID uuid.UUID) (*uuid.UUID, error) {
	var id uuid.UUID
	err := r.db.QueryRow(ctx, `
		SELECT id FROM job_postings
		WHERE canonical_url = $1 AND (visibility = 'public' OR submitted_by_session_id = $2)
		ORDER BY visibility = 'public' DESC
		LIMIT 1`, canonical, sessionID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &id, nil
}

// FetchBlocked: true jika host (atau domain induknya) ada di blocked_fetch_domains.
func (r *CatalogRepository) FetchBlocked(ctx context.Context, host string) (bool, error) {
	var blocked bool
	err := r.db.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM blocked_fetch_domains WHERE $1 = domain OR $1 LIKE '%.' || domain)`,
		strings.ToLower(host)).Scan(&blocked)
	return blocked, err
}

// CountSubmittedSince: jumlah lowongan yang dibuat sesi sejak waktu tertentu (batas harian F-UL-8).
func (r *CatalogRepository) CountSubmittedSince(ctx context.Context, sessionID uuid.UUID, since time.Time) (int, error) {
	var n int
	err := r.db.QueryRow(ctx, `
		SELECT count(*) FROM job_postings WHERE submitted_by_session_id = $1 AND created_at >= $2`,
		sessionID, since).Scan(&n)
	return n, err
}

// CreatePrivate menyimpan lowongan dari tempel link sebagai lowongan pribadi sesi. Jika sesi sudah
// punya lowongan dengan URL yang sama, mengembalikan *DuplicateError berisi id lowongan itu.
func (r *CatalogRepository) CreatePrivate(ctx context.Context, in model.JobInput, sessionID uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	err := r.db.QueryRow(ctx, `
		INSERT INTO job_postings
			(title, company, location, source_name, source_url, canonical_url, collected_at, raw_text,
			 origin, visibility, submitted_by_session_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'user', 'private', $9)
		RETURNING id`,
		in.Title, in.Company, in.Location, in.SourceName, in.SourceURL, in.CanonicalURL, in.CollectedAt, in.RawText,
		sessionID).Scan(&id)
	if constraint, ok := uniqueViolation(err); ok && constraint == "uq_job_postings_canonical_private" {
		dup := &DuplicateError{Constraint: constraint}
		if lookupErr := r.db.QueryRow(ctx, `
			SELECT id::text FROM job_postings WHERE canonical_url = $1 AND submitted_by_session_id = $2`,
			in.CanonicalURL, sessionID).Scan(&dup.ExistingID); lookupErr != nil {
			return uuid.Nil, lookupErr
		}
		return uuid.Nil, dup
	}
	return id, err
}
