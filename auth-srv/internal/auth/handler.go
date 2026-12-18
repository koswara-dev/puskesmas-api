package auth

import (
	"errors"
	"io"
	"net/http"

	"auth-srv/pkg/middleware"
	"auth-srv/pkg/response"
	"github.com/gin-gonic/gin"
)

// Handler exposes HTTP authentication and user profile photo endpoints.
type Handler struct {
	svc *Service
}

// NewHandler creates a new auth Handler.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// Login godoc
// @Summary Login pengguna Puskesmas
// @Description Autentikasi username & password dan menghasilkan JWT dengan klaim tenant_id dan role
// @Tags Auth
// @Accept json
// @Produce json
// @Param body body LoginRequest true "Kredensial login"
// @Success 200 {object} response.APIResponse{data=LoginResponse}
// @Failure 400 {object} response.APIResponse
// @Failure 401 {object} response.APIResponse
// @Router /auth/login [post]
func (h *Handler) Login(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "username dan password wajib diisi", err.Error())
		return
	}

	res, err := h.svc.Login(
		c.Request.Context(),
		c.GetString(middleware.CorrelationIDContextKey),
		c.ClientIP(),
		req,
	)
	if err != nil {
		if errors.Is(err, ErrInvalidCredentials) {
			response.JSONError(c, http.StatusUnauthorized, ErrInvalidCredentials.Error(), nil)
			return
		}
		response.InternalError(c, "gagal memproses login")
		return
	}

	response.OK(c, "login berhasil", res, nil)
}

// UploadMyPhoto godoc
// @Summary Upload foto profil user ke MinIO
// @Description Mengunggah foto profil (JPEG/PNG/WEBP, maks 2 MB) milik user yang sedang login
// @Tags Auth
// @Accept multipart/form-data
// @Produce json
// @Security BearerAuth
// @Param X-Tenant-ID header string false "Tenant UUID"
// @Param photo formData file true "File foto (JPEG/PNG/WEBP, maks 2 MB)"
// @Success 200 {object} response.APIResponse{data=PhotoResponse}
// @Failure 400 {object} response.APIResponse
// @Failure 401 {object} response.APIResponse
// @Failure 403 {object} response.APIResponse
// @Router /auth/me/photo [post]
func (h *Handler) UploadMyPhoto(c *gin.Context) {
	fileHeader, err := c.FormFile("photo")
	if err != nil {
		response.BadRequest(c, "file foto wajib dikirim pada field 'photo'", err.Error())
		return
	}
	if fileHeader.Size > MaxPhotoSizeBytes {
		response.BadRequest(c, "ukuran foto maksimal 2 MB", nil)
		return
	}

	f, err := fileHeader.Open()
	if err != nil {
		response.BadRequest(c, "gagal membaca file foto", err.Error())
		return
	}
	defer func() { _ = f.Close() }()

	data, err := io.ReadAll(io.LimitReader(f, MaxPhotoSizeBytes+1))
	if err != nil {
		response.BadRequest(c, "gagal membaca konten file foto", err.Error())
		return
	}

	res, err := h.svc.UploadMyPhoto(
		c.Request.Context(),
		c.GetString(middleware.TenantIDContextKey),
		c.GetString(middleware.UserIDContextKey),
		c.GetString(middleware.UserRoleContextKey),
		c.GetString(middleware.CorrelationIDContextKey),
		c.ClientIP(),
		data,
	)
	if err != nil {
		if errors.Is(err, ErrPhotoValidation) {
			response.BadRequest(c, err.Error(), nil)
			return
		}
		response.InternalError(c, "gagal mengunggah foto profil")
		return
	}

	response.OK(c, "foto profil berhasil diunggah", res, nil)
}

// GetMyPhoto godoc
// @Summary Ambil URL foto profil user
// @Description Mengembalikan photo_key dan presigned URL MinIO (berlaku 15 menit) milik user yang sedang login
// @Tags Auth
// @Produce json
// @Security BearerAuth
// @Param X-Tenant-ID header string false "Tenant UUID"
// @Success 200 {object} response.APIResponse{data=PhotoResponse}
// @Failure 401 {object} response.APIResponse
// @Failure 403 {object} response.APIResponse
// @Failure 404 {object} response.APIResponse
// @Router /auth/me/photo [get]
func (h *Handler) GetMyPhoto(c *gin.Context) {
	res, err := h.svc.GetMyPhoto(
		c.Request.Context(),
		c.GetString(middleware.TenantIDContextKey),
		c.GetString(middleware.UserIDContextKey),
	)
	if err != nil {
		if errors.Is(err, ErrPhotoNotFound) || errors.Is(err, ErrUserNotFound) {
			response.NotFound(c, err.Error())
			return
		}
		response.InternalError(c, "gagal mengambil foto profil")
		return
	}

	response.OK(c, "foto profil ditemukan", res, nil)
}
