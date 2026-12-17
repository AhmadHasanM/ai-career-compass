package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/ahmadhasan/ai-career-compass/backend/internal/httpx"
	"github.com/ahmadhasan/ai-career-compass/backend/internal/middleware"
	"github.com/ahmadhasan/ai-career-compass/backend/internal/service"
)

type JobsHandler struct {
	catalog *service.CatalogService
	links   *service.JobLinkService
	roadmap *service.RoadmapService
}

// List: GET /api/jobs?q=&location=&work_type=&level=&skill=&source=&sort=&limit=&offset=
func (h *JobsHandler) List(c *gin.Context) {
	limit, ok := queryInt(c, "limit")
	if !ok {
		return
	}
	offset, ok := queryInt(c, "offset")
	if !ok {
		return
	}
	out, err := h.catalog.List(c.Request.Context(), middleware.SessionID(c), service.JobListParams{
		Q: c.Query("q"), Location: c.Query("location"), WorkType: c.Query("work_type"), Level: c.Query("level"),
		Skill: c.Query("skill"), Source: c.Query("source"), Sort: c.Query("sort"), Limit: limit, Offset: offset,
	})
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

// Mine: GET /api/jobs/mine — lowongan pribadi yang ditambahkan sesi ini.
func (h *JobsHandler) Mine(c *gin.Context) {
	out, err := h.catalog.Mine(c.Request.Context(), middleware.SessionID(c))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": out})
}

// Get: GET /api/jobs/:id
func (h *JobsHandler) Get(c *gin.Context) {
	id, ok := paramUUID(c, "id")
	if !ok {
		return
	}
	out, err := h.catalog.Get(c.Request.Context(), middleware.SessionID(c), id)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

// Similar: GET /api/jobs/:id/similar
func (h *JobsHandler) Similar(c *gin.Context) {
	id, ok := paramUUID(c, "id")
	if !ok {
		return
	}
	out, err := h.catalog.Similar(c.Request.Context(), middleware.SessionID(c), id)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": out})
}

// Status: GET /api/jobs/:id/status — dipolling halaman detail selama ekstraksi berjalan.
func (h *JobsHandler) Status(c *gin.Context) {
	id, ok := paramUUID(c, "id")
	if !ok {
		return
	}
	out, err := h.catalog.Status(c.Request.Context(), middleware.SessionID(c), id)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

// Gap: GET /api/jobs/:id/gap
func (h *JobsHandler) Gap(c *gin.Context) {
	id, ok := paramUUID(c, "id")
	if !ok {
		return
	}
	out, err := h.catalog.Gap(c.Request.Context(), middleware.SessionID(c), id)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

// Roadmap: POST /api/jobs/:id/roadmap — rencana belajar untuk lowongan ini.
func (h *JobsHandler) Roadmap(c *gin.Context) {
	id, ok := paramUUID(c, "id")
	if !ok {
		return
	}
	out, err := h.roadmap.GenerateForJob(c.Request.Context(), middleware.SessionID(c), id)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, out)
}

// Preview: POST /api/jobs/from-link/preview {url}
func (h *JobsHandler) Preview(c *gin.Context) {
	var req struct {
		URL string `json:"url"`
	}
	if !decodeJSON(c, &req) {
		return
	}
	out, err := h.links.Preview(c.Request.Context(), middleware.SessionID(c), req.URL)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

// FromLink: POST /api/jobs/from-link {url,title,company,location,raw_text}
func (h *JobsHandler) FromLink(c *gin.Context) {
	var req service.LinkJobRequest
	if !decodeJSON(c, &req) {
		return
	}
	out, err := h.links.Create(c.Request.Context(), middleware.SessionID(c), req)
	if err != nil {
		respondError(c, err)
		return
	}
	status := http.StatusCreated
	if out.Existing {
		status = http.StatusOK
	}
	c.JSON(status, out)
}

// List: GET /api/roadmaps — roadmap terbaru per target milik sesi.
func (h *RoadmapHandler) List(c *gin.Context) {
	out, err := h.svc.List(c.Request.Context(), middleware.SessionID(c))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": out})
}

// UpdateNode: PATCH /api/roadmap/nodes/:id {status}
func (h *RoadmapHandler) UpdateNode(c *gin.Context) {
	id, ok := paramUUID(c, "id")
	if !ok {
		return
	}
	var req struct {
		Status string `json:"status"`
	}
	if !decodeJSON(c, &req) {
		return
	}
	out, err := h.svc.UpdateNodeStatus(c.Request.Context(), middleware.SessionID(c), id, req.Status)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

// queryUUID membaca query UUID opsional. Menulis 400 jika diisi tapi tidak valid.
func queryUUID(c *gin.Context, name string) (*uuid.UUID, bool) {
	raw := c.Query(name)
	if raw == "" {
		return nil, true
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		httpx.AbortValidation(c, http.StatusBadRequest, "parameter tidak valid", map[string]string{name: "harus UUID"})
		return nil, false
	}
	return &id, true
}
