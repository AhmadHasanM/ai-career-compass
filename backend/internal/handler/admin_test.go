package handler_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/ahmadhasan/ai-career-compass/backend/internal/testutil"
)

func createJob(t *testing.T, a *api, url string) string {
	t.Helper()
	job := map[string]any{
		"title": "AI Engineer", "company": "PT Contoh", "source_name": "JobStreet",
		"source_url": url, "collected_at": "2026-09-20", "raw_text": testutil.LongText(),
	}
	r := a.do(http.MethodPost, "/api/admin/jobs", job, "X-Admin-Token", adminToken)
	if r.Code != http.StatusCreated {
		t.Fatalf("create = %d %v", r.Code, r.Body)
	}
	return r.Body["id"].(string)
}

func TestAdminJobReview(t *testing.T) {
	a := newAPI(t)
	auth := []string{"X-Admin-Token", adminToken}
	db := testutil.DB(t) // DB() mengosongkan tabel, jadi dipanggil sebelum membuat data

	if r := a.do(http.MethodGet, "/api/admin/jobs", nil); r.Code != http.StatusUnauthorized {
		t.Fatalf("tanpa token = %d, ingin 401", r.Code)
	}

	id := createJob(t, a, "https://id.jobstreet.com/id/job/1")
	other := createJob(t, a, "https://id.jobstreet.com/id/job/2")

	r := a.do(http.MethodGet, "/api/admin/jobs?status=pending&q=contoh", nil, auth...)
	if r.Code != http.StatusOK || r.Body["total"] != float64(2) || r.Body["target"] != float64(100) {
		t.Fatalf("list = %d %v", r.Code, r.Body)
	}
	if c := r.Body["counts"].(map[string]any); c["pending"] != float64(2) {
		t.Errorf("counts = %v", c)
	}
	if r := a.do(http.MethodGet, "/api/admin/jobs?status=aneh", nil, auth...); r.Code != http.StatusUnprocessableEntity {
		t.Errorf("status tidak valid = %d", r.Code)
	}
	if r := a.do(http.MethodGet, "/api/admin/jobs?limit=999", nil, auth...); r.Code != http.StatusUnprocessableEntity {
		t.Errorf("limit besar = %d", r.Code)
	}

	r = a.do(http.MethodGet, "/api/admin/jobs/"+id, nil, auth...)
	if r.Code != http.StatusOK || r.Body["raw_text"] == "" || r.Body["origin"] != "admin" {
		t.Fatalf("get = %d %v", r.Code, r.Body)
	}
	if r := a.do(http.MethodGet, "/api/admin/jobs/bukan-uuid", nil, auth...); r.Code != http.StatusBadRequest {
		t.Errorf("id tidak valid = %d", r.Code)
	}
	if r := a.do(http.MethodGet, "/api/admin/jobs/00000000-0000-0000-0000-000000000000", nil, auth...); r.Code != http.StatusNotFound {
		t.Errorf("id tidak ada = %d", r.Code)
	}

	// Tandai selesai agar terlihat status kembali pending saat teks diganti.
	if _, err := db.Exec(context.Background(), `UPDATE job_postings SET extraction_status = 'done' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	r = a.do(http.MethodPatch, "/api/admin/jobs/"+id, map[string]any{"title": "Senior AI Engineer", "level": "senior"}, auth...)
	job, _ := r.Body["job"].(map[string]any)
	if r.Code != http.StatusOK || job["title"] != "Senior AI Engineer" || job["level"] != "senior" ||
		job["company"] != "PT Contoh" || job["extraction_status"] != "done" {
		t.Fatalf("patch metadata = %d %v", r.Code, r.Body)
	}
	newText := testutil.LongText() + " Pengalaman LangChain."
	r = a.do(http.MethodPatch, "/api/admin/jobs/"+id, map[string]any{"raw_text": newText, "company": ""}, auth...)
	job, _ = r.Body["job"].(map[string]any)
	if r.Code != http.StatusOK || job["extraction_status"] != "pending" || !strings.HasSuffix(job["raw_text"].(string), "LangChain.") ||
		job["company"] != nil || r.Body["processing_queued"] != false {
		t.Fatalf("patch teks = %d %v", r.Code, r.Body)
	}

	// URL milik lowongan lain → 409 dengan existing_id.
	r = a.do(http.MethodPatch, "/api/admin/jobs/"+id,
		map[string]any{"source_url": "https://www.jobstreet.co.id/id/ai-jobs?jobId=2"}, auth...)
	if r.Code != http.StatusConflict || r.Body["existing_id"] != other {
		t.Fatalf("patch duplikat = %d %v", r.Code, r.Body)
	}
	r = a.do(http.MethodPatch, "/api/admin/jobs/"+id, map[string]any{"level": "boss"}, auth...)
	if r.Code != http.StatusUnprocessableEntity || errFields(r)["level"] == nil {
		t.Fatalf("patch invalid = %d %v", r.Code, r.Body)
	}
	if r := a.do(http.MethodPatch, "/api/admin/jobs/"+id, `{"extraction_status":"done"}`, auth...); r.Code != http.StatusBadRequest {
		t.Errorf("field tak dikenal = %d", r.Code)
	}

	r = a.do(http.MethodPost, "/api/admin/jobs/"+id+"/process", nil, auth...)
	if r.Code != http.StatusAccepted || r.Body["processing_queued"] != false {
		t.Fatalf("process = %d %v", r.Code, r.Body)
	}

	if r := a.do(http.MethodDelete, "/api/admin/jobs/"+id, nil, auth...); r.Code != http.StatusNoContent {
		t.Fatalf("delete = %d %v", r.Code, r.Body)
	}
	if r := a.do(http.MethodDelete, "/api/admin/jobs/"+id, nil, auth...); r.Code != http.StatusNotFound {
		t.Errorf("delete ulang = %d", r.Code)
	}
}

func TestAdminUnmappedSkills(t *testing.T) {
	a := newAPI(t)
	auth := []string{"X-Admin-Token", adminToken}
	db := testutil.DB(t)
	ctx := context.Background()

	// Dua lowongan review (punya role, belum ada skill terpetakan) dengan "LangSmith"; satu juga punya "Foo".
	var ids [2]string
	for i := range ids {
		if err := db.QueryRow(ctx, `
			INSERT INTO job_postings (title, role_id, source_name, raw_text, extraction_status)
			VALUES ('AI Engineer', (SELECT id FROM roles WHERE slug = 'ai-engineer'), 'test', 'x', 'review')
			RETURNING id`).Scan(&ids[i]); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(ctx, `
		INSERT INTO unmapped_skills (job_id, raw_name, requirement_type, evidence) VALUES
			($1, 'LangSmith', 'required', 'pakai LangSmith'),
			($2, 'langsmith', 'preferred', NULL),
			($2, 'Foo', 'preferred', NULL)`, ids[0], ids[1]); err != nil {
		t.Fatal(err)
	}

	r := a.do(http.MethodGet, "/api/admin/unmapped-skills", nil, auth...)
	items, _ := r.Body["items"].([]any)
	if r.Code != http.StatusOK || len(items) != 2 {
		t.Fatalf("unmapped = %d %v", r.Code, r.Body)
	}
	top := items[0].(map[string]any)
	if top["job_count"] != float64(2) || top["required_count"] != float64(1) || top["sample_evidence"] != "pakai LangSmith" {
		t.Errorf("grup teratas = %v", top)
	}

	var skillID int
	if err := db.QueryRow(ctx, `SELECT id FROM skills WHERE slug = 'python'`).Scan(&skillID); err != nil {
		t.Fatal(err)
	}
	resolve := "/api/admin/unmapped-skills/resolve"
	if r := a.do(http.MethodPost, resolve, map[string]any{"raw_name": "langsmith", "action": "map"}, auth...); r.Code != http.StatusUnprocessableEntity {
		t.Errorf("map tanpa skill_id = %d", r.Code)
	}
	if r := a.do(http.MethodPost, resolve, map[string]any{"raw_name": "langsmith", "action": "map", "skill_id": 999999}, auth...); r.Code != http.StatusNotFound {
		t.Errorf("skill tidak ada = %d", r.Code)
	}

	r = a.do(http.MethodPost, resolve, map[string]any{"raw_name": "LANGSMITH", "action": "map", "skill_id": skillID, "add_alias": true}, auth...)
	if r.Code != http.StatusOK || r.Body["jobs_updated"] != float64(2) || r.Body["jobs_done"] != float64(2) || r.Body["alias_added"] != true {
		t.Fatalf("map = %d %v", r.Code, r.Body)
	}
	var req string
	if err := db.QueryRow(ctx, `SELECT requirement_type FROM job_skills WHERE job_id = $1 AND skill_id = $2`, ids[0], skillID).Scan(&req); err != nil || req != "required" {
		t.Errorf("job_skills = %q %v, ingin required", req, err)
	}
	if r := a.do(http.MethodPost, resolve, map[string]any{"raw_name": "langsmith", "action": "map", "skill_id": skillID}, auth...); r.Code != http.StatusNotFound {
		t.Errorf("map ulang = %d, ingin 404", r.Code)
	}

	r = a.do(http.MethodPost, resolve, map[string]any{"raw_name": "foo", "action": "ignore"}, auth...)
	if r.Code != http.StatusOK || r.Body["jobs_updated"] != float64(1) {
		t.Fatalf("ignore = %d %v", r.Code, r.Body)
	}
	r = a.do(http.MethodGet, "/api/admin/unmapped-skills?status=ignored", nil, auth...)
	if items, _ := r.Body["items"].([]any); r.Code != http.StatusOK || len(items) != 1 {
		t.Errorf("ignored = %d %v", r.Code, r.Body)
	}
	if r := a.do(http.MethodPost, resolve, map[string]any{"raw_name": "foo", "action": "hapus"}, auth...); r.Code != http.StatusUnprocessableEntity {
		t.Errorf("action tidak valid = %d", r.Code)
	}
}
