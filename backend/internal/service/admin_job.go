package service

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/ahmadhasan/ai-career-compass/backend/internal/model"
	"github.com/ahmadhasan/ai-career-compass/backend/internal/repository"
)

const (
	adminDefaultLimit = 50
	adminMaxLimit     = 200
	// MarketJobsTarget: target lowongan asli di PRD Fase 2 (tujuan 1).
	MarketJobsTarget = 100
)

// AdminJobService: review lowongan dan skill tak terpetakan dari halaman admin.
type AdminJobService struct {
	repo      *repository.AdminJobRepository
	jobs      *JobService // validasi lowongan dipakai bersama dengan POST /api/admin/jobs
	processor JobProcessor
	log       *slog.Logger
}

func NewAdminJobService(repo *repository.AdminJobRepository, jobs *JobService, processor JobProcessor, log *slog.Logger) *AdminJobService {
	return &AdminJobService{repo: repo, jobs: jobs, processor: processor, log: log}
}

func clampPage(limit, offset int) (int, int, error) {
	var v validator
	switch {
	case limit == 0:
		limit = adminDefaultLimit
	case limit < 0 || limit > adminMaxLimit:
		v.add("limit", "harus 1–200")
	}
	if offset < 0 {
		v.add("offset", "tidak boleh negatif")
	}
	return limit, offset, v.err()
}

func (s *AdminJobService) List(ctx context.Context, status, q string, limit, offset int) (*model.AdminJobList, error) {
	limit, offset, err := clampPage(limit, offset)
	if err != nil {
		return nil, err
	}
	var st *string
	if status != "" {
		if !slices.Contains(model.ExtractionStatuses, status) {
			return nil, &ValidationError{Fields: map[string]string{
				"status": "harus salah satu dari: " + strings.Join(model.ExtractionStatuses, ", ")}}
		}
		st = &status
	}
	items, total, err := s.repo.List(ctx, st, strings.TrimSpace(q), limit, offset)
	if err != nil {
		return nil, err
	}
	counts, market, err := s.repo.Counts(ctx)
	if err != nil {
		return nil, err
	}
	return &model.AdminJobList{Items: items, Total: total, Counts: counts, MarketJobs: market, Target: MarketJobsTarget}, nil
}

func (s *AdminJobService) Get(ctx context.Context, id uuid.UUID) (*model.AdminJobDetail, error) {
	d, err := s.repo.Get(ctx, id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}

// JobPatch: body PATCH /api/admin/jobs/:id. Field nil tidak diubah; string kosong mengosongkan field opsional.
type JobPatch struct {
	Title      *string `json:"title"`
	Company    *string `json:"company"`
	Level      *string `json:"level"`
	Location   *string `json:"location"`
	WorkType   *string `json:"work_type"`
	SourceName *string `json:"source_name"`
	SourceURL  *string `json:"source_url"`
	PostedDate *string `json:"posted_date"`
	RawText    *string `json:"raw_text"`
}

type AdminJobResult struct {
	Job *model.AdminJobDetail `json:"job"`
	// ProcessingQueued: ai-service menerima permintaan ekstraksi ulang. false jika tidak diminta
	// atau ai-service tidak bisa dihubungi (lowongan tetap pending dan bisa diproses ulang).
	ProcessingQueued bool `json:"processing_queued"`
}

func pick(patch, current *string) *string {
	if patch != nil {
		return patch
	}
	return current
}

func dateString(d interface{ Format(string) string }) string { return d.Format(dateLayout) }

// Update menerapkan patch, memvalidasi lowongan hasil gabungan dengan aturan yang sama seperti
// saat dibuat, lalu memicu ekstraksi ulang jika teks lowongan berubah.
func (s *AdminJobService) Update(ctx context.Context, id uuid.UUID, patch JobPatch) (*AdminJobResult, error) {
	cur, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	collected := dateString(cur.CollectedAt)
	req := JobRequest{
		Title:       cur.Title,
		Company:     pick(patch.Company, cur.Company),
		Level:       pick(patch.Level, cur.Level),
		Location:    pick(patch.Location, cur.Location),
		WorkType:    pick(patch.WorkType, cur.WorkType),
		SourceName:  cur.SourceName,
		SourceURL:   pick(patch.SourceURL, cur.SourceURL),
		CollectedAt: &collected,
		RawText:     cur.RawText,
	}
	if patch.Title != nil {
		req.Title = *patch.Title
	}
	if patch.SourceName != nil {
		req.SourceName = *patch.SourceName
	}
	if patch.RawText != nil {
		req.RawText = *patch.RawText
	}
	if patch.PostedDate != nil {
		req.PostedDate = patch.PostedDate
	} else if cur.PostedDate != nil {
		p := dateString(*cur.PostedDate)
		req.PostedDate = &p
	}

	in, err := s.jobs.validate(req)
	if err != nil {
		return nil, err
	}
	textChanged, err := s.repo.Update(ctx, id, in)
	var dup *repository.DuplicateError
	switch {
	case errors.Is(err, repository.ErrNotFound):
		return nil, ErrNotFound
	case errors.As(err, &dup):
		return nil, &ConflictError{Message: "lowongan dengan URL ini sudah ada", ExistingID: dup.ExistingID}
	case err != nil:
		return nil, err
	}

	res := &AdminJobResult{}
	if textChanged {
		if err := s.repo.RefreshSkillDemand(ctx); err != nil {
			return nil, err
		}
		res.ProcessingQueued = s.trigger(ctx, id)
	}
	if res.Job, err = s.Get(ctx, id); err != nil {
		return nil, err
	}
	return res, nil
}

// Process meminta ai-service mengekstrak ulang lowongan.
func (s *AdminJobService) Process(ctx context.Context, id uuid.UUID) (*AdminJobResult, error) {
	ok, err := s.repo.Exists(ctx, id)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrNotFound
	}
	res := &AdminJobResult{ProcessingQueued: s.trigger(ctx, id)}
	if res.Job, err = s.Get(ctx, id); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *AdminJobService) trigger(ctx context.Context, id uuid.UUID) bool {
	if s.processor == nil {
		return false
	}
	if err := s.processor.ProcessJob(context.WithoutCancel(ctx), id); err != nil {
		s.log.Warn("gagal memicu pemrosesan lowongan", "job_id", id, "error", err)
		return false
	}
	return true
}

func (s *AdminJobService) Delete(ctx context.Context, id uuid.UUID) error {
	err := s.repo.Delete(ctx, id)
	if errors.Is(err, repository.ErrNotFound) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	return s.repo.RefreshSkillDemand(ctx)
}

var unmappedStatuses = []string{"pending", "mapped", "ignored"}

func (s *AdminJobService) Unmapped(ctx context.Context, status string, limit int) ([]model.UnmappedGroup, error) {
	if status == "" {
		status = "pending"
	}
	if !slices.Contains(unmappedStatuses, status) {
		return nil, &ValidationError{Fields: map[string]string{
			"status": "harus salah satu dari: " + strings.Join(unmappedStatuses, ", ")}}
	}
	limit, _, err := clampPage(limit, 0)
	if err != nil {
		return nil, err
	}
	return s.repo.UnmappedGroups(ctx, status, limit)
}

// ResolveUnmappedRequest: body POST /api/admin/unmapped-skills/resolve.
type ResolveUnmappedRequest struct {
	RawName string `json:"raw_name"`
	Action  string `json:"action"` // map | ignore
	SkillID *int   `json:"skill_id"`
	// AddAlias: tambahkan raw_name sebagai alias skill agar ekstraksi berikutnya langsung cocok.
	// Alias di database terhapus saat seed ulang taxonomy; tambahkan juga ke data/taxonomy/skills.yaml.
	AddAlias bool `json:"add_alias"`
}

func (s *AdminJobService) ResolveUnmapped(ctx context.Context, req ResolveUnmappedRequest) (*model.ResolveUnmappedResult, error) {
	var v validator
	name := strings.TrimSpace(req.RawName)
	if name == "" {
		v.add("raw_name", "wajib diisi")
	}
	switch req.Action {
	case "map":
		if req.SkillID == nil || *req.SkillID <= 0 {
			v.add("skill_id", "wajib diisi untuk action map")
		}
	case "ignore":
	default:
		v.add("action", "harus map atau ignore")
	}
	if err := v.err(); err != nil {
		return nil, err
	}

	var (
		res model.ResolveUnmappedResult
		err error
	)
	if req.Action == "map" {
		res, err = s.repo.MapUnmapped(ctx, name, *req.SkillID, req.AddAlias)
	} else {
		res, err = s.repo.IgnoreUnmapped(ctx, name)
	}
	if errors.Is(err, repository.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if req.Action == "map" {
		if err := s.repo.RefreshSkillDemand(ctx); err != nil {
			return nil, err
		}
	}
	return &res, nil
}
