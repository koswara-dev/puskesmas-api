package master

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"master-srv/pkg/middleware"
	"master-srv/pkg/response"
	"master-srv/pkg/validator"

	"github.com/gin-gonic/gin"
)

// Handler exposes HTTP REST endpoints for Master Data.
type Handler struct {
	svc      *Service
	audit    AuditClient
	importer *PatientImportManager
}

// NewHandler creates a new Master Data Handler.
func NewHandler(svc *Service, auditClients ...AuditClient) *Handler {
	var ac AuditClient
	if len(auditClients) > 0 {
		ac = auditClients[0]
	}
	return &Handler{svc: svc, audit: ac}
}

// SetImporter attaches a PatientImportManager to handle bulk CSV imports.
func (h *Handler) SetImporter(importer *PatientImportManager) {
	h.importer = importer
}

// CreatePatient godoc
// @Summary Registrasi pasien baru
// @Tags Patients
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param X-Tenant-ID header string false "Tenant UUID"
// @Param body body CreatePatientRequest true "Data pasien"
// @Success 201 {object} response.APIResponse{data=PatientResponse}
// @Failure 400,401,403,409 {object} response.APIResponse
// @Router /patients [post]
func (h *Handler) CreatePatient(c *gin.Context) {
	var req CreatePatientRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "format payload pasien tidak valid", err.Error())
		return
	}
	res, err := h.svc.CreatePatient(c.Request.Context(), c.GetString(middleware.TenantIDContextKey), req)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	if h.audit != nil {
		h.audit.Record(
			c.Request.Context(),
			c.GetString(middleware.TenantIDContextKey),
			c.GetString(middleware.CorrelationIDContextKey),
			c.GetString(middleware.UserIDContextKey),
			c.GetString(middleware.UserRoleContextKey),
			"CREATE_PATIENT",
			"patients",
			res.ID,
			c.ClientIP(),
			map[string]string{"nik_masked": res.NIKMasked},
		)
	}
	response.Created(c, "pasien berhasil didaftarkan", res)
}

// SearchPatientByNIK godoc
// @Summary Cari pasien berdasarkan NIK (No PII in URL)
// @Tags Patients
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param X-Tenant-ID header string false "Tenant UUID"
// @Param body body SearchPatientByNIKRequest true "NIK pasien"
// @Success 200 {object} response.APIResponse{data=PatientResponse}
// @Failure 400,401,403,404 {object} response.APIResponse
// @Router /patients/search [post]
func (h *Handler) SearchPatientByNIK(c *gin.Context) {
	var req SearchPatientByNIKRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "format pencarian NIK tidak valid", err.Error())
		return
	}
	res, err := h.svc.SearchPatientByNIK(c.Request.Context(), c.GetString(middleware.TenantIDContextKey), req.NIK)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	response.OK(c, "pasien ditemukan", res, nil)
}

// ValidateBPJS godoc
// @Summary Validasi NIK, Nomor BPJS & Gender
// @Tags Patients
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param X-Tenant-ID header string false "Tenant UUID"
// @Param body body ValidateBPJSRequest true "Data validasi BPJS"
// @Success 200 {object} response.APIResponse{data=ValidateBPJSResponse}
// @Failure 400,401,403 {object} response.APIResponse
// @Router /patients/validate-bpjs [post]
func (h *Handler) ValidateBPJS(c *gin.Context) {
	var req ValidateBPJSRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "request body tidak valid", "field nik, no_bpjs, dan gender wajib diisi")
		return
	}
	res, err := h.svc.ValidateBPJS(req)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	response.OK(c, "data BPJS valid", res, nil)
}

// GetPatientByID godoc
// @Summary Detail pasien by UUID
// @Tags Patients
// @Produce json
// @Security BearerAuth
// @Param X-Tenant-ID header string false "Tenant UUID"
// @Param id path string true "Patient UUID"
// @Success 200 {object} response.APIResponse{data=PatientResponse}
// @Failure 400,401,403,404 {object} response.APIResponse
// @Router /patients/{id} [get]
func (h *Handler) GetPatientByID(c *gin.Context) {
	res, err := h.svc.GetPatientByID(c.Request.Context(), c.GetString(middleware.TenantIDContextKey), c.Param("id"))
	if err != nil {
		handleServiceError(c, err)
		return
	}
	response.OK(c, "detail pasien", res, nil)
}

// ListPatients godoc
// @Summary Daftar pasien terpaginasi
// @Tags Patients
// @Produce json
// @Security BearerAuth
// @Param X-Tenant-ID header string false "Tenant UUID"
// @Param page query int false "Halaman (>= 1)" default(1)
// @Param limit query int false "Batas per halaman (1..100)" default(10)
// @Param q query string false "Cari berdasarkan nama"
// @Success 200 {object} response.APIResponse{data=[]PatientResponse}
// @Failure 400,401,403 {object} response.APIResponse
// @Router /patients [get]
func (h *Handler) ListPatients(c *gin.Context) {
	page, limit, err := validator.ParsePagination(c.Query("page"), c.Query("limit"))
	if err != nil {
		response.BadRequest(c, err.Error(), nil)
		return
	}
	items, total, err := h.svc.ListPatients(c.Request.Context(), c.GetString(middleware.TenantIDContextKey), page, limit, c.Query("q"))
	if err != nil {
		handleServiceError(c, err)
		return
	}
	response.OK(c, "daftar pasien", items, response.PaginationMeta{Page: page, Limit: limit, Total: total})
}

// UpdatePatient godoc
// @Summary Perbarui data pasien
// @Tags Patients
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param X-Tenant-ID header string false "Tenant UUID"
// @Param id path string true "Patient UUID"
// @Param body body UpdatePatientRequest true "Data pembaruan pasien"
// @Success 200 {object} response.APIResponse{data=PatientResponse}
// @Failure 400,401,403,404,409 {object} response.APIResponse
// @Router /patients/{id} [put]
func (h *Handler) UpdatePatient(c *gin.Context) {
	var req UpdatePatientRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "format pembaruan pasien tidak valid", err.Error())
		return
	}
	res, err := h.svc.UpdatePatient(c.Request.Context(), c.GetString(middleware.TenantIDContextKey), c.Param("id"), req)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	if h.audit != nil {
		h.audit.Record(
			c.Request.Context(),
			c.GetString(middleware.TenantIDContextKey),
			c.GetString(middleware.CorrelationIDContextKey),
			c.GetString(middleware.UserIDContextKey),
			c.GetString(middleware.UserRoleContextKey),
			"UPDATE_PATIENT",
			"patients",
			res.ID,
			c.ClientIP(),
			map[string]string{"nik_masked": res.NIKMasked},
		)
	}
	response.OK(c, "data pasien diperbarui", res, nil)
}

// CreateClinic godoc
// @Summary Buat master poli
// @Tags Clinics
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param X-Tenant-ID header string false "Tenant UUID"
// @Param body body CreateClinicRequest true "Data poli"
// @Success 201 {object} response.APIResponse{data=ClinicResponse}
// @Failure 400,401,403,409 {object} response.APIResponse
// @Router /clinics [post]
func (h *Handler) CreateClinic(c *gin.Context) {
	var req CreateClinicRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "format payload poli tidak valid", err.Error())
		return
	}
	res, err := h.svc.CreateClinic(c.Request.Context(), c.GetString(middleware.TenantIDContextKey), req)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	response.Created(c, "poli berhasil dibuat", res)
}

// ListClinics godoc
// @Summary Daftar master poli
// @Tags Clinics
// @Produce json
// @Security BearerAuth
// @Param X-Tenant-ID header string false "Tenant UUID"
// @Param page query int false "Halaman" default(1)
// @Param limit query int false "Batas (1..100)" default(10)
// @Success 200 {object} response.APIResponse{data=[]ClinicResponse}
// @Failure 400,401,403 {object} response.APIResponse
// @Router /clinics [get]
func (h *Handler) ListClinics(c *gin.Context) {
	page, limit, err := validator.ParsePagination(c.Query("page"), c.Query("limit"))
	if err != nil {
		response.BadRequest(c, err.Error(), nil)
		return
	}
	items, total, err := h.svc.ListClinics(c.Request.Context(), c.GetString(middleware.TenantIDContextKey), page, limit)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	response.OK(c, "daftar poli", items, response.PaginationMeta{Page: page, Limit: limit, Total: total})
}

// CreateDoctor godoc
// @Summary Buat master dokter
// @Tags Doctors
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param X-Tenant-ID header string false "Tenant UUID"
// @Param body body CreateDoctorRequest true "Data dokter"
// @Success 201 {object} response.APIResponse{data=DoctorResponse}
// @Failure 400,401,403,404,409 {object} response.APIResponse
// @Router /doctors [post]
func (h *Handler) CreateDoctor(c *gin.Context) {
	var req CreateDoctorRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "format payload dokter tidak valid", err.Error())
		return
	}
	res, err := h.svc.CreateDoctor(c.Request.Context(), c.GetString(middleware.TenantIDContextKey), req)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	response.Created(c, "dokter berhasil didaftarkan", res)
}

// ListDoctors godoc
// @Summary Daftar master dokter
// @Tags Doctors
// @Produce json
// @Security BearerAuth
// @Param X-Tenant-ID header string false "Tenant UUID"
// @Param page query int false "Halaman" default(1)
// @Param limit query int false "Batas (1..100)" default(10)
// @Param clinic_id query string false "Filter berdasarkan Clinic UUID"
// @Success 200 {object} response.APIResponse{data=[]DoctorResponse}
// @Failure 400,401,403 {object} response.APIResponse
// @Router /doctors [get]
func (h *Handler) ListDoctors(c *gin.Context) {
	page, limit, err := validator.ParsePagination(c.Query("page"), c.Query("limit"))
	if err != nil {
		response.BadRequest(c, err.Error(), nil)
		return
	}
	items, total, err := h.svc.ListDoctors(c.Request.Context(), c.GetString(middleware.TenantIDContextKey), page, limit, c.Query("clinic_id"))
	if err != nil {
		handleServiceError(c, err)
		return
	}
	response.OK(c, "daftar dokter", items, response.PaginationMeta{Page: page, Limit: limit, Total: total})
}

// ValidateVisitRefs handles POST /internal/v1/master/validate-visit for inter-service validation.
func (h *Handler) ValidateVisitRefs(c *gin.Context) {
	var req ValidateVisitRefsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "format validasi referensi kunjungan tidak valid", err.Error())
		return
	}
	res, err := h.svc.ValidateVisitRefs(c.Request.Context(), c.GetString(middleware.TenantIDContextKey), req)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	response.OK(c, "referensi master kunjungan valid", res, nil)
}

const maxImportCSVBytes = 25 << 20 // 25 MB

// ImportPatients godoc
// @Summary Bulk import pasien dari CSV menggunakan worker pool (async)
// @Tags Patients
// @Accept multipart/form-data
// @Produce json
// @Security BearerAuth
// @Param X-Tenant-ID header string false "Tenant UUID"
// @Param file formData file true "File CSV pasien (nik,full_name,birth_date,gender,bpjs_number,phone,address)"
// @Success 202 {object} response.APIResponse{data=ImportJobResult}
// @Failure 400,401,403,503 {object} response.APIResponse
// @Router /patients/import [post]
func (h *Handler) ImportPatients(c *gin.Context) {
	if h.importer == nil {
		response.JSONError(c, http.StatusServiceUnavailable, "layanan bulk import belum aktif", nil)
		return
	}

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxImportCSVBytes)
	fh, err := c.FormFile("file")
	if err != nil {
		response.BadRequest(c, "file CSV wajib dikirim pada field 'file' (maks 25 MB)", err.Error())
		return
	}
	if !strings.EqualFold(filepath.Ext(fh.Filename), ".csv") {
		response.BadRequest(c, "ekstensi file harus .csv", nil)
		return
	}

	tmpFile, err := os.CreateTemp("", "puskesmas-import-*.csv")
	if err != nil {
		response.InternalError(c, "gagal menyiapkan penyimpanan sementara import")
		return
	}
	tmpPath := tmpFile.Name()
	_ = tmpFile.Close()

	if err := c.SaveUploadedFile(fh, tmpPath); err != nil {
		_ = os.Remove(tmpPath)
		response.InternalError(c, "gagal menyimpan file upload CSV")
		return
	}

	job, err := h.importer.StartImport(
		c.GetString(middleware.TenantIDContextKey),
		c.GetString(middleware.CorrelationIDContextKey),
		c.GetString(middleware.UserIDContextKey),
		c.GetString(middleware.UserRoleContextKey),
		c.ClientIP(),
		tmpPath,
	)
	if err != nil {
		_ = os.Remove(tmpPath)
		response.BadRequest(c, "gagal memulai proses import", err.Error())
		return
	}

	response.JSONSuccess(c, http.StatusAccepted, "proses bulk import pasien dimulai", job, nil)
}

// GetImportStatus godoc
// @Summary Cek status & progres job bulk import pasien
// @Tags Patients
// @Produce json
// @Security BearerAuth
// @Param X-Tenant-ID header string false "Tenant UUID"
// @Param job_id path string true "Import Job UUID"
// @Success 200 {object} response.APIResponse{data=ImportJobResult}
// @Failure 401,403,404 {object} response.APIResponse
// @Router /patients/import/{job_id} [get]
func (h *Handler) GetImportStatus(c *gin.Context) {
	if h.importer == nil {
		response.JSONError(c, http.StatusServiceUnavailable, "layanan bulk import belum aktif", nil)
		return
	}
	job, ok := h.importer.GetJob(c.GetString(middleware.TenantIDContextKey), c.Param("job_id"))
	if !ok {
		response.NotFound(c, "job import tidak ditemukan")
		return
	}
	response.OK(c, "status job import pasien", job, nil)
}

func handleServiceError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrValidation):
		response.JSONError(c, http.StatusBadRequest, err.Error(), nil)
	case errors.Is(err, ErrNotFound):
		response.JSONError(c, http.StatusNotFound, err.Error(), nil)
	case errors.Is(err, ErrConflict):
		response.JSONError(c, http.StatusConflict, err.Error(), nil)
	default:
		// Do not leak raw PostgreSQL/internal error details (OWASP API8:2023).
		response.InternalError(c, "terjadi kesalahan internal server")
	}
}
