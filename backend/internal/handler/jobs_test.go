package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ahmadhasan/ai-career-compass/backend/internal/config"
	"github.com/ahmadhasan/ai-career-compass/backend/internal/model"
	"github.com/ahmadhasan/ai-career-compass/backend/internal/testutil"
)

// jobIDByTitle memakai pool yang sudah ada; testutil.DB(t) mengosongkan tabel.
func jobIDByTitle(t *testing.T, db *pgxpool.Pool, title string) string {
	t.Helper()
	var id string
	if err := db.QueryRow(context.Background(),
		`SELECT id FROM job_postings WHERE title = $1`, title).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestJobCatalog(t *testing.T) {
	a := newAPI(t)
	db := testutil.DB(t)
	seedJobs(t, db, marketJobs)
	seedHiddenJobs(t, db)

	// Tanpa sesi: hanya lowongan publik selesai berteks penuh, terbaru dulu, tanpa skor.
	r := a.do(http.MethodGet, "/api/jobs", nil)
	var list model.JobList
	decodeInto(t, r.Body, &list)
	if r.Code != http.StatusOK || list.Total != 5 || list.HasProfile || list.Sort != "newest" {
		t.Fatalf("list anonim = %d %+v", r.Code, r.Body)
	}
	if list.Items[0].Title != "Job 5" || list.Items[0].MatchScore != nil {
		t.Errorf("item pertama = %+v", list.Items[0])
	}
	for _, it := range list.Items {
		if it.Title == "Tersembunyi" || it.Title == "Job 4" {
			t.Errorf("lowongan pribadi/snippet/pending ikut tampil: %s", it.Title)
		}
	}

	// Dengan profil (Docker intermediate): default urut kecocokan. Job 5 (Docker wajib, mid) = 100.
	h := userWithProfile(t, a)
	r = a.do(http.MethodGet, "/api/jobs", nil, h...)
	decodeInto(t, r.Body, &list)
	if !list.HasProfile || list.Sort != "match" || list.Items[0].Title != "Job 5" || *list.Items[0].MatchScore != 100 {
		t.Fatalf("list dengan profil = %+v", r.Body)
	}

	r = a.do(http.MethodGet, "/api/jobs?skill=rag&sort=newest", nil)
	decodeInto(t, r.Body, &list)
	if list.Total != 3 || list.Items[0].Title != "Job 3" {
		t.Errorf("filter skill rag = %+v", r.Body)
	}
	if r := a.do(http.MethodGet, "/api/jobs?q=job%200", nil); r.Body["total"] != 1.0 {
		t.Errorf("q = %v", r.Body)
	}
	if r := a.do(http.MethodGet, "/api/jobs?level=boss&limit=500", nil); r.Code != http.StatusUnprocessableEntity {
		t.Errorf("validasi = %d %v", r.Code, r.Body)
	}

	// Detail Job 0: skill wajib dulu.
	job0 := jobIDByTitle(t, db, "Job 0")
	r = a.do(http.MethodGet, "/api/jobs/"+job0, nil)
	var detail model.JobDetail
	decodeInto(t, r.Body, &detail)
	if r.Code != http.StatusOK || len(detail.Skills) != 3 || detail.Skills[2].Slug != "docker" || detail.IsMine {
		t.Fatalf("detail = %d %+v", r.Code, r.Body)
	}
	if r := a.do(http.MethodGet, "/api/jobs/"+jobIDByTitle(t, db, "Job 4"), nil); r.Code != http.StatusNotFound {
		t.Errorf("lowongan pending = %d", r.Code)
	}
	if r := a.do(http.MethodGet, "/api/jobs/bukan-uuid", nil); r.Code != http.StatusBadRequest {
		t.Errorf("id tidak valid = %d", r.Code)
	}
	r = a.do(http.MethodGet, "/api/jobs/"+job0+"/similar", nil)
	if items, _ := r.Body["items"].([]any); r.Code != http.StatusOK || len(items) == 0 {
		t.Errorf("similar = %d %v", r.Code, r.Body)
	}

	// Gap Job 0 (Python wajib, RAG wajib, Docker opsional): (0+0+1)/(2+2+1) = 20.
	r = a.do(http.MethodGet, "/api/jobs/"+job0+"/gap", nil, h...)
	var gap model.JobGap
	decodeInto(t, r.Body, &gap)
	if r.Code != http.StatusOK || gap.MatchScore != 20 || gap.Counts.Match != 1 || gap.Counts.Missing != 2 || gap.NotAIRole {
		t.Fatalf("gap = %d %+v", r.Code, r.Body)
	}
	if r := a.do(http.MethodGet, "/api/jobs/"+job0+"/gap", nil); r.Code != http.StatusUnauthorized {
		t.Errorf("gap tanpa sesi = %d", r.Code)
	}
	if r := a.do(http.MethodGet, "/api/jobs/"+job0+"/gap", nil, "X-Session-Id", a.newSession()); errCode(r) != "profile_required" {
		t.Errorf("gap tanpa profil = %d %v", r.Code, r.Body)
	}
}

// fakeLinkAI meniru ai-service untuk alur tempel link.
func fakeLinkAI(t *testing.T, processCalls *atomic.Int32) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/internal/fetch-page":
			var req struct{ URL string }
			_ = json.NewDecoder(r.Body).Decode(&req)
			if strings.Contains(req.URL, "gagal") {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusUnprocessableEntity)
				_, _ = w.Write([]byte(`{"detail":{"code":"robots_disallowed","message":"Situs ini melarang pengambilan otomatis."}}`))
				return
			}
			title, company := "AI Engineer", "PT Contoh"
			_ = json.NewEncoder(w).Encode(model.FetchedPage{FinalURL: req.URL, Title: &title, Company: &company,
				Text: strings.Repeat("Membangun aplikasi LLM dengan Python. ", 20)})
		case strings.HasSuffix(r.URL.Path, "/process"):
			processCalls.Add(1)
			w.WriteHeader(http.StatusAccepted)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
}

func TestJobFromLink(t *testing.T) {
	var processCalls atomic.Int32
	ai := fakeLinkAI(t, &processCalls)
	defer ai.Close()
	a := newAPI(t, func(c *config.Config) { c.AIServiceURL, c.LinkJobsPerDay = ai.URL, 2 })
	db := testutil.DB(t)
	seedJobs(t, db, marketJobs)
	owner := userWithProfile(t, a)
	other := []string{"X-Session-Id", a.newSession()}
	link := "https://careers.contoh.co.id/jobs/42?utm_source=x"

	preview := func(url string) model.LinkPreview {
		t.Helper()
		r := a.do(http.MethodPost, "/api/jobs/from-link/preview", map[string]any{"url": url}, owner...)
		if r.Code != http.StatusOK {
			t.Fatalf("preview %s = %d %v", url, r.Code, r.Body)
		}
		var p model.LinkPreview
		decodeInto(t, r.Body, &p)
		return p
	}
	if p := preview("https://www.linkedin.com/jobs/view/123"); p.Mode != "paste" || p.Reason != "blocked" {
		t.Errorf("linkedin = %+v", p)
	}
	if p := preview(link); p.Mode != "fetched" || p.Title == nil || *p.Title != "AI Engineer" || p.RawText == nil || len(*p.RawText) < 300 {
		t.Errorf("fetched = %+v", p)
	}
	if p := preview("https://contoh.com/gagal"); p.Mode != "paste" || p.Reason != "fetch_failed" || !strings.Contains(p.Message, "melarang") {
		t.Errorf("gagal = %+v", p)
	}
	if r := a.do(http.MethodPost, "/api/jobs/from-link/preview", map[string]any{"url": "http://contoh.com/a"}, owner...); r.Code != http.StatusUnprocessableEntity || errFields(r)["url"] == nil {
		t.Errorf("http = %d %v", r.Code, r.Body)
	}

	body := map[string]any{"url": link, "title": "AI Engineer", "company": "PT Contoh", "raw_text": "pendek"}
	if r := a.do(http.MethodPost, "/api/jobs/from-link", body, owner...); r.Code != http.StatusUnprocessableEntity || errFields(r)["raw_text"] == nil {
		t.Fatalf("teks pendek = %d %v", r.Code, r.Body)
	}
	body["raw_text"] = strings.Repeat("Kami mencari AI Engineer yang menguasai Python dan RAG. ", 10)
	r := a.do(http.MethodPost, "/api/jobs/from-link", body, owner...)
	var created model.LinkJobResult
	decodeInto(t, r.Body, &created)
	if r.Code != http.StatusCreated || created.Existing || !created.ProcessingQueued || processCalls.Load() != 1 {
		t.Fatalf("create = %d %+v", r.Code, r.Body)
	}
	jobID := created.JobID.String()

	// Link yang sama (tanpa parameter pelacak) memakai lowongan yang sudah ada.
	body["url"] = "https://careers.contoh.co.id/jobs/42"
	r = a.do(http.MethodPost, "/api/jobs/from-link", body, owner...)
	if r.Code != http.StatusOK || r.Body["existing"] != true || r.Body["job_id"] != jobID {
		t.Errorf("duplikat = %d %v", r.Code, r.Body)
	}
	if p := preview(link); p.Mode != "existing" || p.ExistingJobID == nil || p.ExistingJobID.String() != jobID {
		t.Errorf("preview link lama = %+v", p)
	}

	// Pribadi: hanya pemiliknya yang melihat; tidak masuk katalog publik.
	if r := a.do(http.MethodGet, "/api/jobs/"+jobID, nil, other...); r.Code != http.StatusNotFound {
		t.Errorf("sesi lain = %d", r.Code)
	}
	if r := a.do(http.MethodGet, "/api/jobs/"+jobID, nil); r.Code != http.StatusNotFound {
		t.Errorf("anonim = %d", r.Code)
	}
	r = a.do(http.MethodGet, "/api/jobs/"+jobID, nil, owner...)
	if r.Code != http.StatusOK || r.Body["is_mine"] != true || r.Body["visibility"] != "private" {
		t.Fatalf("pemilik = %d %v", r.Code, r.Body)
	}
	if r := a.do(http.MethodGet, "/api/jobs/"+jobID+"/status", nil, owner...); r.Body["extraction_status"] != "pending" {
		t.Errorf("status = %v", r.Body)
	}
	if r := a.do(http.MethodGet, "/api/jobs/"+jobID+"/gap", nil, owner...); r.Code != http.StatusConflict || errCode(r) != "job_not_ready" {
		t.Errorf("gap sebelum ekstraksi = %d %v", r.Code, r.Body)
	}
	if r := a.do(http.MethodGet, "/api/jobs/mine", nil, owner...); len(r.Body["items"].([]any)) != 1 {
		t.Errorf("mine = %v", r.Body)
	}
	if r := a.do(http.MethodGet, "/api/jobs?q=contoh", nil, owner...); r.Body["total"] != 0.0 {
		t.Errorf("lowongan pribadi masuk katalog: %v", r.Body)
	}

	// Kuota harian (2): satu lowongan baru lagi boleh, berikutnya 429.
	body["url"] = "https://careers.contoh.co.id/jobs/43"
	if r := a.do(http.MethodPost, "/api/jobs/from-link", body, owner...); r.Code != http.StatusCreated {
		t.Fatalf("kedua = %d %v", r.Code, r.Body)
	}
	body["url"] = "https://careers.contoh.co.id/jobs/44"
	r = a.do(http.MethodPost, "/api/jobs/from-link", body, owner...)
	if r.Code != http.StatusTooManyRequests || errCode(r) != "quota_exceeded" || r.Header.Get("Retry-After") == "" {
		t.Errorf("kuota = %d %v", r.Code, r.Body)
	}

	// Setelah ekstraksi selesai: gap dan roadmap khusus lowongan ini.
	ctx := context.Background()
	if _, err := db.Exec(ctx, `
		WITH j AS (UPDATE job_postings SET extraction_status = 'done', level = 'junior',
		               role_id = (SELECT id FROM roles WHERE slug = 'ai-engineer')
		           WHERE id = $1 RETURNING id)
		INSERT INTO job_skills (job_id, skill_id, requirement_type)
		SELECT j.id, s.id, CASE s.slug WHEN 'docker' THEN 'preferred' ELSE 'required' END
		FROM j, skills s WHERE s.slug IN ('rag', 'docker')`, jobID); err != nil {
		t.Fatal(err)
	}
	r = a.do(http.MethodGet, "/api/jobs/"+jobID+"/gap", nil, owner...)
	var gap model.JobGap
	decodeInto(t, r.Body, &gap)
	if r.Code != http.StatusOK || gap.Counts.Missing != 1 || gap.Counts.Match != 1 || gap.ExpectedLevel != "beginner" {
		t.Fatalf("gap = %d %+v", r.Code, r.Body)
	}

	if r := a.do(http.MethodGet, "/api/roadmap?job_id="+jobID, nil, owner...); r.Code != http.StatusNotFound {
		t.Errorf("roadmap sebelum dibuat = %d", r.Code)
	}
	if r := a.do(http.MethodPost, "/api/jobs/"+jobID+"/roadmap", nil, other...); r.Code != http.StatusNotFound {
		t.Errorf("roadmap oleh sesi lain = %d", r.Code)
	}
	r = a.do(http.MethodPost, "/api/jobs/"+jobID+"/roadmap", nil, owner...)
	var rm model.Roadmap
	decodeInto(t, r.Body, &rm)
	if r.Code != http.StatusCreated || rm.Job == nil || rm.Job.ID.String() != jobID || rm.Version != 1 {
		t.Fatalf("roadmap lowongan = %d %+v", r.Code, r.Body)
	}
	// RAG butuh Python (prasyarat, belum dimiliki); Docker sudah cukup.
	var order []string
	for _, n := range rm.Nodes {
		order = append(order, n.Slug)
	}
	if strings.Join(order, ",") != "python,rag" || !strings.Contains(*rm.Nodes[1].Rationale, "wajib untuk AI Engineer di PT Contoh") {
		t.Errorf("nodes = %v %q", order, *rm.Nodes[1].Rationale)
	}
	r = a.do(http.MethodGet, "/api/roadmap?job_id="+jobID, nil, owner...)
	if r.Code != http.StatusOK || r.Body["id"] != rm.ID.String() {
		t.Errorf("GET roadmap lowongan = %d %v", r.Code, r.Body)
	}
	if r := a.do(http.MethodGet, "/api/roadmap", nil, owner...); r.Code != http.StatusNotFound {
		t.Errorf("roadmap pasar tidak boleh tertukar dengan roadmap lowongan: %d", r.Code)
	}
	r = a.do(http.MethodGet, "/api/roadmaps", nil, owner...)
	items, _ := r.Body["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["job_title"] != "AI Engineer" {
		t.Errorf("roadmaps = %v", r.Body)
	}
}

func TestRoadmapNodeStatus(t *testing.T) {
	a := newAPI(t)
	seedJobs(t, testutil.DB(t), marketJobs)
	h := userWithProfile(t, a)
	r := a.do(http.MethodPost, "/api/roadmap/generate", nil, h...)
	var rm model.Roadmap
	decodeInto(t, r.Body, &rm)
	if r.Code != http.StatusCreated || rm.Nodes[0].Slug != "python" {
		t.Fatalf("generate = %d %v", r.Code, r.Body)
	}
	node := "/api/roadmap/nodes/" + rm.Nodes[0].ID.String()

	if r := a.do(http.MethodPatch, node, map[string]any{"status": "selesai"}, h...); r.Code != http.StatusUnprocessableEntity {
		t.Errorf("status tidak valid = %d", r.Code)
	}
	if r := a.do(http.MethodPatch, node, map[string]any{"status": "done"}, "X-Session-Id", a.newSession()); r.Code != http.StatusNotFound {
		t.Errorf("sesi lain = %d", r.Code)
	}
	if r := a.do(http.MethodPatch, node, map[string]any{"status": "in_progress"}, h...); r.Code != http.StatusOK || r.Body["skill_added"] != false {
		t.Errorf("in_progress = %d %v", r.Code, r.Body)
	}
	if r := a.do(http.MethodPatch, node, map[string]any{"status": "done"}, h...); r.Body["skill_added"] != true {
		t.Errorf("done = %d %v", r.Code, r.Body)
	}
	if r := a.do(http.MethodPatch, node, map[string]any{"status": "done"}, h...); r.Body["skill_added"] != false {
		t.Errorf("done ulang = %v", r.Body)
	}
	r = a.do(http.MethodGet, "/api/profile", nil, h...)
	var p model.Profile
	decodeInto(t, r.Body, &p)
	found := false
	for _, sk := range p.Skills {
		if sk.Slug == "python" && sk.Proficiency == "beginner" {
			found = true
		}
	}
	if !found {
		t.Errorf("python tidak masuk profil: %+v", p.Skills)
	}
	r = a.do(http.MethodGet, "/api/roadmap", nil, h...)
	decodeInto(t, r.Body, &rm)
	if rm.Nodes[0].Status != "done" {
		t.Errorf("status node = %s", rm.Nodes[0].Status)
	}
}
