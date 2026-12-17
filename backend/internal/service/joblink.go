package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/ahmadhasan/ai-career-compass/backend/internal/model"
	"github.com/ahmadhasan/ai-career-compass/backend/internal/repository"
)

const fetchPageTimeout = 15 * time.Second

// PageFetcher mengambil satu halaman lowongan lewat ai-service (dengan perlindungan SSRF).
type PageFetcher interface {
	FetchPage(ctx context.Context, url string) (*model.FetchedPage, error)
}

// FetchError: halaman tidak bisa diambil atau isinya bukan teks lowongan. Message aman ditampilkan ke user.
type FetchError struct {
	Code    string
	Message string
}

func (e *FetchError) Error() string { return e.Code + ": " + e.Message }

// JobLinkService: alur "analisis lowongan dari link" (PRD 6.6). Lowongan yang ditambahkan user bersifat
// pribadi: hanya terlihat oleh sesinya dan tidak masuk statistik pasar maupun retrieval chat user lain.
type JobLinkService struct {
	catalog   *repository.CatalogRepository
	jobs      *JobService // validasi field lowongan dipakai bersama
	fetcher   PageFetcher // nil = selalu minta user menempel teks
	processor JobProcessor
	perDay    int
	log       *slog.Logger
	now       func() time.Time
}

func NewJobLinkService(catalog *repository.CatalogRepository, jobs *JobService, fetcher PageFetcher,
	processor JobProcessor, perDay int, log *slog.Logger) *JobLinkService {
	return &JobLinkService{catalog: catalog, jobs: jobs, fetcher: fetcher, processor: processor, perDay: perDay,
		log: log, now: time.Now}
}

// knownSources: nama yang ditampilkan untuk domain lowongan populer.
var knownSources = map[string]string{
	"linkedin.com": "LinkedIn", "jobstreet.com": "JobStreet", "jobstreet.co.id": "JobStreet",
	"glints.com": "Glints", "glints.id": "Glints", "kalibrr.com": "Kalibrr", "kalibrr.id": "Kalibrr",
	"indeed.com": "Indeed", "techinasia.com": "Tech in Asia", "greenhouse.io": "Greenhouse",
	"lever.co": "Lever", "ashbyhq.com": "Ashby", "workable.com": "Workable",
}

// SourceName: nama sumber dari host, misal "id.jobstreet.com" -> "JobStreet", "karier.contoh.co.id" -> "karier.contoh.co.id".
func SourceName(host string) string {
	host = strings.TrimPrefix(strings.ToLower(host), "www.")
	for domain, name := range knownSources {
		if host == domain || strings.HasSuffix(host, "."+domain) {
			return name
		}
	}
	return host
}

// parseLink memvalidasi URL dari user: wajib https, dengan host (F-UL-1).
func parseLink(raw string) (u *url.URL, canonical string, err error) {
	raw = strings.TrimSpace(raw)
	invalid := &ValidationError{Fields: map[string]string{"url": "harus link https yang valid"}}
	if raw == "" {
		return nil, "", &ValidationError{Fields: map[string]string{"url": "wajib diisi"}}
	}
	if len(raw) > 2000 {
		return nil, "", invalid
	}
	u, err = url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return nil, "", invalid
	}
	canonical = CanonicalURL(raw)
	if canonical == "" {
		return nil, "", invalid
	}
	return u, canonical, nil
}

// Preview memeriksa link sebelum lowongan disimpan: sudah ada, boleh dibuka server, atau harus ditempel.
func (s *JobLinkService) Preview(ctx context.Context, sessionID uuid.UUID, rawURL string) (*model.LinkPreview, error) {
	u, canonical, err := parseLink(rawURL)
	if err != nil {
		return nil, err
	}
	out := &model.LinkPreview{URL: strings.TrimSpace(rawURL), CanonicalURL: canonical, SourceName: SourceName(u.Hostname())}

	existing, err := s.catalog.FindByURL(ctx, canonical, sessionID)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		out.Mode, out.ExistingJobID = "existing", existing
		return out, nil
	}

	blocked, err := s.catalog.FetchBlocked(ctx, u.Hostname())
	if err != nil {
		return nil, err
	}
	if blocked {
		out.Mode, out.Reason = "paste", "blocked"
		out.Message = fmt.Sprintf("%s tidak mengizinkan halamannya dibuka otomatis. Salin teks lowongan dari browser lalu tempel di sini.", out.SourceName)
		return out, nil
	}
	if s.fetcher == nil {
		out.Mode, out.Reason, out.Message = "paste", "fetch_failed", "Pengambilan halaman sedang tidak tersedia. Tempel teks lowongannya di sini."
		return out, nil
	}

	fctx, cancel := context.WithTimeout(ctx, fetchPageTimeout)
	defer cancel()
	page, err := s.fetcher.FetchPage(fctx, out.URL)
	if err != nil {
		out.Mode, out.Reason = "paste", "fetch_failed"
		var fe *FetchError
		if errors.As(err, &fe) {
			out.Message = fe.Message
		} else {
			s.log.Warn("gagal mengambil halaman lowongan", "host", u.Hostname(), "error", err)
			out.Message = "Halaman tidak bisa dibuka dari server. Tempel teks lowongannya di sini."
		}
		return out, nil
	}
	text := truncateRunes(strings.TrimSpace(page.Text), maxRawTextChars)
	out.Mode, out.RawText = "fetched", &text
	out.Title, out.Company, out.Location = page.Title, page.Company, page.Location
	return out, nil
}

// LinkJobRequest: body POST /api/jobs/from-link. Judul, perusahaan, dan lokasi bisa dikoreksi user dari pratinjau.
type LinkJobRequest struct {
	URL      string  `json:"url"`
	Title    string  `json:"title"`
	Company  *string `json:"company"`
	Location *string `json:"location"`
	RawText  string  `json:"raw_text"`
}

// Create menyimpan lowongan pribadi lalu memicu ekstraksi. Link yang sudah ada memakai lowongan yang ada.
func (s *JobLinkService) Create(ctx context.Context, sessionID uuid.UUID, req LinkJobRequest) (*model.LinkJobResult, error) {
	u, canonical, urlErr := parseLink(req.URL)
	source := ""
	if u != nil {
		source = SourceName(u.Hostname())
	}
	link := strings.TrimSpace(req.URL)
	in, err := s.jobs.validate(JobRequest{
		Title: req.Title, Company: req.Company, Location: req.Location, SourceName: source, SourceURL: &link,
		RawText: req.RawText,
	})
	if urlErr != nil || err != nil {
		return nil, mergeValidation(urlErr, err) // pesan URL didahulukan
	}
	in.CanonicalURL = &canonical

	existing, err := s.catalog.FindByURL(ctx, canonical, sessionID)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return &model.LinkJobResult{JobID: *existing, Existing: true}, nil
	}

	since := s.now().Add(-24 * time.Hour)
	n, err := s.catalog.CountSubmittedSince(ctx, sessionID, since)
	if err != nil {
		return nil, err
	}
	if n >= s.perDay {
		return nil, &QuotaError{
			Message:           fmt.Sprintf("batas %d lowongan baru per hari sudah tercapai; coba lagi besok", s.perDay),
			RetryAfterSeconds: 3600,
		}
	}

	id, err := s.catalog.CreatePrivate(ctx, in, sessionID)
	var dup *repository.DuplicateError
	if errors.As(err, &dup) {
		existingID, parseErr := uuid.Parse(dup.ExistingID)
		if parseErr != nil {
			return nil, parseErr
		}
		return &model.LinkJobResult{JobID: existingID, Existing: true}, nil
	}
	if err != nil {
		return nil, err
	}

	res := &model.LinkJobResult{JobID: id}
	if s.processor != nil {
		if err := s.processor.ProcessJob(context.WithoutCancel(ctx), id); err != nil {
			s.log.Warn("gagal memicu pemrosesan lowongan user", "job_id", id, "error", err)
		} else {
			res.ProcessingQueued = true
		}
	}
	return res, nil
}

// mergeValidation menggabungkan error validasi field lowongan dan URL; error lain dikembalikan apa adanya.
func mergeValidation(errs ...error) error {
	fields := map[string]string{}
	for _, err := range errs {
		if err == nil {
			continue
		}
		var ve *ValidationError
		if !errors.As(err, &ve) {
			return err
		}
		for k, v := range ve.Fields {
			if k == "source_url" || k == "source_name" {
				k = "url" // user hanya mengisi URL; nama sumber diturunkan darinya
			}
			if _, ok := fields[k]; !ok {
				fields[k] = v
			}
		}
	}
	return &ValidationError{Fields: fields}
}
