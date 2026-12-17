package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/ahmadhasan/ai-career-compass/backend/internal/httpx"
	"github.com/ahmadhasan/ai-career-compass/backend/internal/service"
)

// paramUUID membaca parameter path UUID. Menulis 400 jika tidak valid.
func paramUUID(c *gin.Context, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param(name))
	if err != nil {
		httpx.AbortValidation(c, http.StatusBadRequest, "parameter tidak valid", map[string]string{name: "harus UUID"})
		return uuid.Nil, false
	}
	return id, true
}

type AdminReviewHandler struct{ svc *service.AdminJobService }

// List: GET /api/admin/jobs?status=&q=&limit=&offset=
func (h *AdminReviewHandler) List(c *gin.Context) {
	limit, ok := queryInt(c, "limit")
	if !ok {
		return
	}
	offset, ok := queryInt(c, "offset")
	if !ok {
		return
	}
	out, err := h.svc.List(c.Request.Context(), c.Query("status"), c.Query("q"), limit, offset)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

// Get: GET /api/admin/jobs/:id
func (h *AdminReviewHandler) Get(c *gin.Context) {
	id, ok := paramUUID(c, "id")
	if !ok {
		return
	}
	out, err := h.svc.Get(c.Request.Context(), id)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

// Update: PATCH /api/admin/jobs/:id
func (h *AdminReviewHandler) Update(c *gin.Context) {
	id, ok := paramUUID(c, "id")
	if !ok {
		return
	}
	var patch service.JobPatch
	if !decodeJSON(c, &patch) {
		return
	}
	out, err := h.svc.Update(c.Request.Context(), id, patch)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

// Process: POST /api/admin/jobs/:id/process
func (h *AdminReviewHandler) Process(c *gin.Context) {
	id, ok := paramUUID(c, "id")
	if !ok {
		return
	}
	out, err := h.svc.Process(c.Request.Context(), id)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusAccepted, out)
}

// Delete: DELETE /api/admin/jobs/:id
func (h *AdminReviewHandler) Delete(c *gin.Context) {
	id, ok := paramUUID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.Delete(c.Request.Context(), id); err != nil {
		respondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// Unmapped: GET /api/admin/unmapped-skills?status=pending&limit=
func (h *AdminReviewHandler) Unmapped(c *gin.Context) {
	limit, ok := queryInt(c, "limit")
	if !ok {
		return
	}
	out, err := h.svc.Unmapped(c.Request.Context(), c.Query("status"), limit)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": out})
}

// ResolveUnmapped: POST /api/admin/unmapped-skills/resolve
func (h *AdminReviewHandler) ResolveUnmapped(c *gin.Context) {
	var req service.ResolveUnmappedRequest
	if !decodeJSON(c, &req) {
		return
	}
	out, err := h.svc.ResolveUnmapped(c.Request.Context(), req)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}
