package audit

import (
	"auth-srv/pkg/middleware"
	"auth-srv/pkg/response"
	"auth-srv/pkg/validator"
	"github.com/gin-gonic/gin"
)

// Handler exposes read-only audit log endpoints for ADMIN users.
type Handler struct {
	repo Repository
}

// NewHandler creates a new audit Handler.
func NewHandler(repo Repository) *Handler {
	return &Handler{repo: repo}
}

// List godoc
// @Summary Daftar audit trail (ADMIN)
// @Description Mengambil daftar log audit append-only terpaginasi pada tenant terkait
// @Tags Audit
// @Produce json
// @Security BearerAuth
// @Param X-Tenant-ID header string false "Tenant UUID"
// @Param page query int false "Nomor halaman (>= 1)" default(1)
// @Param limit query int false "Jumlah data per halaman (1..100)" default(10)
// @Success 200 {object} response.APIResponse{data=[]AuditLog}
// @Failure 400 {object} response.APIResponse
// @Failure 401 {object} response.APIResponse
// @Failure 403 {object} response.APIResponse
// @Router /audit-logs [get]
func (h *Handler) List(c *gin.Context) {
	page, limit, err := validator.ParsePagination(c.Query("page"), c.Query("limit"))
	if err != nil {
		response.BadRequest(c, err.Error(), nil)
		return
	}

	items, total, err := h.repo.List(c.Request.Context(), c.GetString(middleware.TenantIDContextKey), page, limit)
	if err != nil {
		response.InternalError(c, "gagal mengambil audit log")
		return
	}

	response.OK(c, "daftar audit log", items, response.PaginationMeta{
		Page:  page,
		Limit: limit,
		Total: total,
	})
}
