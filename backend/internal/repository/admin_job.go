package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ahmadhasan/ai-career-compass/backend/internal/model"
)

// AdminJobRepository: query untuk halaman admin (review lowongan dan skill tak terpetakan).
type AdminJobRepository struct {
	db *pgxpool.Pool
}

func NewAdminJobRepository(db *pgxpool.Pool) *AdminJobRepository {
	return &AdminJobRepository{db: db}
}

const adminJobSummaryColumns = `
	j.id, j.title, j.company, j.source_name, j.source_url, j.origin, j.visibility, j.text_completeness,
	j.extraction_status, j.extraction_error, r.slug,
	(SELECT count(*) FROM job_skills js WHERE js.job_id = j.id)::int,
	(SELECT count(*) FROM unmapped_skills u WHERE u.job_id = j.id AND u.status = 'pending')::int,
	j.created_at, j.updated_at`

// List: lowongan untuk admin, terbaru dulu. status nil = semua; q mencari di judul dan perusahaan.
func (r *AdminJobRepository) List(ctx context.Context, status *string, q string, limit, offset int) ([]model.AdminJobSummary, int, error) {
	const where = `
		WHERE ($1::text IS NULL OR j.extraction_status = $1)
		  AND ($2 = '' OR j.title ILIKE '%' || $2 || '%' OR j.company ILIKE '%' || $2 || '%')`
	var total int
	if err := r.db.QueryRow(ctx, `SELECT count(*) FROM job_postings j`+where, status, q).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.db.Query(ctx, `
		SELECT `+adminJobSummaryColumns+`
		FROM job_postings j LEFT JOIN roles r ON r.id = j.role_id`+where+`
		ORDER BY j.created_at DESC, j.id
		LIMIT $3 OFFSET $4`, status, q, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[model.AdminJobSummary])
	return items, total, err
}

// Counts: jumlah lowongan per extraction_status, dan jumlah lowongan pasar.
func (r *AdminJobRepository) Counts(ctx context.Context) (map[string]int, int, error) {
	counts := map[string]int{}
	for _, s := range model.ExtractionStatuses {
		counts[s] = 0
	}
	rows, err := r.db.Query(ctx, `SELECT extraction_status, count(*)::int FROM job_postings GROUP BY 1`)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			s string
			n int
		)
		if err := rows.Scan(&s, &n); err != nil {
			return nil, 0, err
		}
		counts[s] = n
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	var market int
	err = r.db.QueryRow(ctx, `SELECT count(*)::int FROM market_job_postings`).Scan(&market)
	return counts, market, err
}

func (r *AdminJobRepository) Get(ctx context.Context, id uuid.UUID) (model.AdminJobDetail, error) {
	var d model.AdminJobDetail
	s := &d.AdminJobSummary
	err := r.db.QueryRow(ctx, `
		SELECT `+adminJobSummaryColumns+`,
		       j.level, j.location, j.work_type, j.posted_date, j.collected_at, j.raw_text, j.listing_status
		FROM job_postings j LEFT JOIN roles r ON r.id = j.role_id
		WHERE j.id = $1`, id).Scan(
		&s.ID, &s.Title, &s.Company, &s.SourceName, &s.SourceURL, &s.Origin, &s.Visibility, &s.TextCompleteness,
		&s.ExtractionStatus, &s.ExtractionError, &s.Role, &s.SkillCount, &s.UnmappedCount, &s.CreatedAt, &s.UpdatedAt,
		&d.Level, &d.Location, &d.WorkType, &d.PostedDate, &d.CollectedAt, &d.RawText, &d.ListingStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return d, ErrNotFound
	}
	if err != nil {
		return d, err
	}

	rows, err := r.db.Query(ctx, `
		SELECT s.id, s.name, s.slug, s.category, js.requirement_type, js.evidence
		FROM job_skills js JOIN skills s ON s.id = js.skill_id
		WHERE js.job_id = $1
		ORDER BY js.requirement_type = 'required' DESC, s.name`, id)
	if err != nil {
		return d, err
	}
	if d.Skills, err = pgx.CollectRows(rows, pgx.RowToStructByPos[model.JobSkill]); err != nil {
		return d, err
	}

	rows, err = r.db.Query(ctx, `
		SELECT id, raw_name, status, requirement_type, evidence, mapped_skill_id
		FROM unmapped_skills WHERE job_id = $1
		ORDER BY status = 'pending' DESC, raw_name`, id)
	if err != nil {
		return d, err
	}
	d.Unmapped, err = pgx.CollectRows(rows, pgx.RowToStructByPos[model.UnmappedSkill])
	return d, err
}

// Update mengganti field yang bisa diedit admin. Jika raw_text berubah, status kembali pending
// (hasil ekstraksi lama tidak lagi sesuai teks) dan textChanged = true.
func (r *AdminJobRepository) Update(ctx context.Context, id uuid.UUID, in model.JobInput) (textChanged bool, err error) {
	err = r.db.QueryRow(ctx, `
		WITH old AS (SELECT raw_text FROM job_postings WHERE id = $1)
		UPDATE job_postings j SET
			title = $2, company = $3, level = $4, location = $5, work_type = $6,
			source_name = $7, source_url = $8, canonical_url = $9, posted_date = $10, collected_at = $11,
			raw_text = $12,
			text_completeness = CASE WHEN old.raw_text IS DISTINCT FROM $12 THEN 'full' ELSE j.text_completeness END,
			extraction_status = CASE WHEN old.raw_text IS DISTINCT FROM $12 THEN 'pending' ELSE j.extraction_status END,
			updated_at = now()
		FROM old
		WHERE j.id = $1
		RETURNING old.raw_text IS DISTINCT FROM $12`,
		id, in.Title, in.Company, in.Level, in.Location, in.WorkType, in.SourceName, in.SourceURL, in.CanonicalURL,
		in.PostedDate, in.CollectedAt, in.RawText).Scan(&textChanged)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, ErrNotFound
	}
	if constraint, ok := uniqueViolation(err); ok && constraint == "uq_job_postings_canonical_public" {
		dup := &DuplicateError{Constraint: constraint}
		if lookupErr := r.db.QueryRow(ctx,
			`SELECT id::text FROM job_postings WHERE canonical_url = $1 AND visibility = 'public' AND id <> $2`,
			in.CanonicalURL, id).Scan(&dup.ExistingID); lookupErr != nil {
			return false, lookupErr
		}
		return false, dup
	}
	return textChanged, err
}

// Delete menghapus lowongan beserta skill, unmapped, dan chunk-nya (cascade + trigger).
func (r *AdminJobRepository) Delete(ctx context.Context, id uuid.UUID) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM job_postings WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *AdminJobRepository) Exists(ctx context.Context, id uuid.UUID) (bool, error) {
	var ok bool
	err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM job_postings WHERE id = $1)`, id).Scan(&ok)
	return ok, err
}

// UnmappedGroups: skill tak terpetakan per nama (tanpa beda huruf besar/kecil), paling sering dulu.
func (r *AdminJobRepository) UnmappedGroups(ctx context.Context, status string, limit int) ([]model.UnmappedGroup, error) {
	rows, err := r.db.Query(ctx, `
		SELECT mode() WITHIN GROUP (ORDER BY raw_name),
		       count(DISTINCT job_id)::int,
		       count(DISTINCT job_id) FILTER (WHERE requirement_type = 'required')::int,
		       (array_agg(evidence ORDER BY created_at DESC) FILTER (WHERE evidence IS NOT NULL))[1]
		FROM unmapped_skills
		WHERE status = $1
		GROUP BY lower(raw_name)
		ORDER BY 2 DESC, 1
		LIMIT $2`, status, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[model.UnmappedGroup])
}

// MapUnmapped memetakan semua skill pending bernama rawName (tanpa beda huruf) ke skillID:
// isi job_skills, tandai mapped, opsional tambah alias, lalu lowongan review yang punya role dan
// kini punya skill menjadi done. skill_demand di-refresh oleh pemanggil.
func (r *AdminJobRepository) MapUnmapped(ctx context.Context, rawName string, skillID int, addAlias bool) (model.ResolveUnmappedResult, error) {
	res := model.ResolveUnmappedResult{RawName: rawName, Action: "map"}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return res, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM skills WHERE id = $1)`, skillID).Scan(&exists); err != nil {
		return res, err
	}
	if !exists {
		return res, ErrNotFound
	}

	rows, err := tx.Query(ctx, `
		UPDATE unmapped_skills SET status = 'mapped', mapped_skill_id = $2
		WHERE status = 'pending' AND lower(raw_name) = lower($1)
		RETURNING job_id, coalesce(requirement_type, 'required'), evidence`, rawName, skillID)
	if err != nil {
		return res, err
	}
	type hit struct {
		jobID    uuid.UUID
		req      string
		evidence *string
	}
	var hits []hit
	for rows.Next() {
		var h hit
		if err := rows.Scan(&h.jobID, &h.req, &h.evidence); err != nil {
			rows.Close()
			return res, err
		}
		hits = append(hits, h)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return res, err
	}
	if len(hits) == 0 {
		return res, ErrNotFound
	}

	jobIDs := make([]uuid.UUID, 0, len(hits))
	for _, h := range hits {
		// Skill yang sudah ada di lowongan dipertahankan, kecuali status wajib menang atas opsional.
		tag, err := tx.Exec(ctx, `
			INSERT INTO job_skills (job_id, skill_id, requirement_type, evidence) VALUES ($1, $2, $3, $4)
			ON CONFLICT (job_id, skill_id) DO UPDATE SET
				requirement_type = CASE WHEN EXCLUDED.requirement_type = 'required' THEN 'required'
				                        ELSE job_skills.requirement_type END,
				evidence = coalesce(job_skills.evidence, EXCLUDED.evidence)`,
			h.jobID, skillID, h.req, h.evidence)
		if err != nil {
			return res, err
		}
		if tag.RowsAffected() > 0 {
			jobIDs = append(jobIDs, h.jobID)
		}
	}
	res.JobsUpdated = len(jobIDs)

	if addAlias {
		tag, err := tx.Exec(ctx, `
			INSERT INTO skill_aliases (skill_id, alias) VALUES ($1, lower(btrim($2)))
			ON CONFLICT (alias) DO NOTHING`, skillID, rawName)
		if err != nil {
			return res, err
		}
		res.AliasAdded = tag.RowsAffected() > 0
	}

	tag, err := tx.Exec(ctx, `
		UPDATE job_postings SET extraction_status = 'done', updated_at = now()
		WHERE id = ANY($1) AND extraction_status = 'review' AND role_id IS NOT NULL`, jobIDs)
	if err != nil {
		return res, err
	}
	res.JobsDone = int(tag.RowsAffected())
	return res, tx.Commit(ctx)
}

// IgnoreUnmapped menandai semua skill pending bernama rawName sebagai ignored.
func (r *AdminJobRepository) IgnoreUnmapped(ctx context.Context, rawName string) (model.ResolveUnmappedResult, error) {
	res := model.ResolveUnmappedResult{RawName: rawName, Action: "ignore"}
	tag, err := r.db.Exec(ctx, `
		UPDATE unmapped_skills SET status = 'ignored'
		WHERE status = 'pending' AND lower(raw_name) = lower($1)`, rawName)
	if err != nil {
		return res, err
	}
	if tag.RowsAffected() == 0 {
		return res, ErrNotFound
	}
	res.JobsUpdated = int(tag.RowsAffected())
	return res, nil
}

func (r *AdminJobRepository) RefreshSkillDemand(ctx context.Context) error {
	_, err := r.db.Exec(ctx, `REFRESH MATERIALIZED VIEW CONCURRENTLY skill_demand`)
	return err
}
