package medical

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"medical-srv/pkg/middleware"
	"medical-srv/pkg/response"
)

// Handler exposes HTTP REST endpoints for outpatient clinical workflows.
type Handler struct {
	svc    *Service
	audit  AuditClient
	notify NotificationClient
}

// NewHandler creates a new medical Handler.
func NewHandler(svc *Service, opts ...interface{}) *Handler {
	h := &Handler{svc: svc}
	for _, opt := range opts {
		switch v := opt.(type) {
		case AuditClient:
			h.audit = v
		case NotificationClient:
			h.notify = v
		}
	}
	return h
}

// RegisterVisit godoc
// @Summary Pendaftaran kunjungan & nomor antrean aman (FOR UPDATE)
// @Tags Visits
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param X-Tenant-ID header string false "Tenant UUID"
// @Param body body CreateVisitRequest true "Data kunjungan"
// @Success 201 {object} response.APIResponse{data=VisitDetailResponse}
// @Failure 400,401,403,404,409 {object} response.APIResponse
// @Router /visits [post]
func (h *Handler) RegisterVisit(c *gin.Context) {
	var req CreateVisitRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "format pendaftaran kunjungan tidak valid", err.Error())
		return
	}
	res, err := h.svc.RegisterVisit(
		c.Request.Context(),
		c.GetString(middleware.TenantIDContextKey),
		c.GetString(middleware.CorrelationIDContextKey),
		req,
	)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	if h.audit != nil {
		h.audit.Record(c.Request.Context(), c.GetString(middleware.TenantIDContextKey), c.GetString(middleware.CorrelationIDContextKey),
			c.GetString(middleware.UserIDContextKey), c.GetString(middleware.UserRoleContextKey),
			"CREATE_VISIT", "visits", res.ID, c.ClientIP(), map[string]string{"status": res.Status})
	}
	if h.notify != nil && res.Queue != nil {
		h.notify.Publish(c.Request.Context(), c.GetString(middleware.TenantIDContextKey), c.GetString(middleware.CorrelationIDContextKey),
			"QUEUE_CREATED", res.ID, res.Queue.QueueCode, "Antrean baru terdaftar: "+res.Queue.QueueCode, c.GetString(middleware.UserRoleContextKey))
	}
	response.Created(c, "kunjungan berhasil didaftarkan", res)
}

// GetVisitDetail godoc
// @Summary Detail & riwayat lengkap kunjungan
// @Tags Visits
// @Produce json
// @Security BearerAuth
// @Param X-Tenant-ID header string false "Tenant UUID"
// @Param id path string true "Visit UUID"
// @Success 200 {object} response.APIResponse{data=VisitDetailResponse}
// @Failure 400,401,403,404 {object} response.APIResponse
// @Router /visits/{id} [get]
func (h *Handler) GetVisitDetail(c *gin.Context) {
	res, err := h.svc.GetVisitDetail(c.Request.Context(), c.GetString(middleware.TenantIDContextKey), c.Param("id"))
	if err != nil {
		handleServiceError(c, err)
		return
	}
	response.OK(c, "detail kunjungan", res, nil)
}

// RecordVitalSign godoc
// @Summary Pencatatan pemeriksaan awal / TTV (NURSE)
// @Tags Clinical
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param X-Tenant-ID header string false "Tenant UUID"
// @Param id path string true "Visit UUID"
// @Param body body RecordVitalSignRequest true "Data TTV"
// @Success 201 {object} response.APIResponse{data=VitalSignResponse}
// @Failure 400,401,403,404,409,422 {object} response.APIResponse
// @Router /visits/{id}/vital-signs [post]
func (h *Handler) RecordVitalSign(c *gin.Context) {
	var req RecordVitalSignRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "format input TTV tidak valid", err.Error())
		return
	}
	res, err := h.svc.RecordVitalSign(c.Request.Context(), c.GetString(middleware.TenantIDContextKey), c.Param("id"), req)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	if h.notify != nil {
		h.notify.Publish(c.Request.Context(), c.GetString(middleware.TenantIDContextKey), c.GetString(middleware.CorrelationIDContextKey),
			"TTV_RECORDED", c.Param("id"), "", "Pemeriksaan awal (TTV) selesai", c.GetString(middleware.UserRoleContextKey))
	}
	response.Created(c, "pemeriksaan awal (TTV) berhasil dicatat", res)
}

// CreateDiagnosis godoc
// @Summary Pencatatan diagnosis dokter (DOCTOR)
// @Tags Clinical
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param X-Tenant-ID header string false "Tenant UUID"
// @Param id path string true "Visit UUID"
// @Param body body CreateDiagnosisRequest true "Data diagnosis"
// @Success 201 {object} response.APIResponse{data=DiagnosisResponse}
// @Failure 400,401,403,404,409,422 {object} response.APIResponse
// @Router /visits/{id}/diagnoses [post]
func (h *Handler) CreateDiagnosis(c *gin.Context) {
	var req CreateDiagnosisRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "format input diagnosis tidak valid", err.Error())
		return
	}
	res, err := h.svc.CreateDiagnosis(c.Request.Context(), c.GetString(middleware.TenantIDContextKey), c.Param("id"), req)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	if h.audit != nil {
		h.audit.Record(c.Request.Context(), c.GetString(middleware.TenantIDContextKey), c.GetString(middleware.CorrelationIDContextKey),
			c.GetString(middleware.UserIDContextKey), c.GetString(middleware.UserRoleContextKey),
			"CREATE_DIAGNOSIS", "diagnoses", res.ID, c.ClientIP(), map[string]string{"icd10_code": res.ICD10Code})
	}
	if h.notify != nil {
		h.notify.Publish(c.Request.Context(), c.GetString(middleware.TenantIDContextKey), c.GetString(middleware.CorrelationIDContextKey),
			"DIAGNOSIS_CREATED", c.Param("id"), "", "Diagnosis dokter tercatat ("+res.ICD10Code+")", c.GetString(middleware.UserRoleContextKey))
	}
	response.Created(c, "diagnosis berhasil dicatat", res)
}

// CreatePrescription godoc
// @Summary Pembuatan resep obat (DOCTOR)
// @Tags Clinical
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param X-Tenant-ID header string false "Tenant UUID"
// @Param id path string true "Visit UUID"
// @Param body body CreatePrescriptionRequest true "Data resep"
// @Success 201 {object} response.APIResponse{data=PrescriptionResponse}
// @Failure 400,401,403,404,409,422 {object} response.APIResponse
// @Router /visits/{id}/prescriptions [post]
func (h *Handler) CreatePrescription(c *gin.Context) {
	var req CreatePrescriptionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "format input resep tidak valid", err.Error())
		return
	}
	res, err := h.svc.CreatePrescription(c.Request.Context(), c.GetString(middleware.TenantIDContextKey), c.Param("id"), req)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	if h.audit != nil {
		h.audit.Record(c.Request.Context(), c.GetString(middleware.TenantIDContextKey), c.GetString(middleware.CorrelationIDContextKey),
			c.GetString(middleware.UserIDContextKey), c.GetString(middleware.UserRoleContextKey),
			"CREATE_PRESCRIPTION", "prescriptions", res.ID, c.ClientIP(), map[string]string{"status": res.Status})
	}
	if h.notify != nil {
		h.notify.Publish(c.Request.Context(), c.GetString(middleware.TenantIDContextKey), c.GetString(middleware.CorrelationIDContextKey),
			"PRESCRIPTION_ISSUED", c.Param("id"), "", "Resep baru diterbitkan untuk farmasi", c.GetString(middleware.UserRoleContextKey))
	}
	response.Created(c, "resep obat berhasil dibuat", res)
}

// DispensePrescription godoc
// @Summary Penyerahan obat / dispense resep (PHARMACIST)
// @Tags Clinical
// @Produce json
// @Security BearerAuth
// @Param X-Tenant-ID header string false "Tenant UUID"
// @Param id path string true "Visit UUID"
// @Success 200 {object} response.APIResponse{data=PrescriptionResponse}
// @Failure 400,401,403,404,409,422 {object} response.APIResponse
// @Router /visits/{id}/prescriptions/dispense [post]
func (h *Handler) DispensePrescription(c *gin.Context) {
	res, err := h.svc.DispensePrescription(c.Request.Context(), c.GetString(middleware.TenantIDContextKey), c.Param("id"))
	if err != nil {
		handleServiceError(c, err)
		return
	}
	if h.audit != nil {
		h.audit.Record(c.Request.Context(), c.GetString(middleware.TenantIDContextKey), c.GetString(middleware.CorrelationIDContextKey),
			c.GetString(middleware.UserIDContextKey), c.GetString(middleware.UserRoleContextKey),
			"DISPENSE_PRESCRIPTION", "prescriptions", res.ID, c.ClientIP(), map[string]string{"status": res.Status})
	}
	if h.notify != nil {
		h.notify.Publish(c.Request.Context(), c.GetString(middleware.TenantIDContextKey), c.GetString(middleware.CorrelationIDContextKey),
			"PRESCRIPTION_DISPENSED", c.Param("id"), "", "Obat telah diserahkan ke pasien", c.GetString(middleware.UserRoleContextKey))
	}
	response.OK(c, "resep obat berhasil diserahkan ke pasien", res, nil)
}

// ExportVisitSummaryPDF godoc
// @Summary Unduh laporan rekap kunjungan (PDF)
// @Tags Reports
// @Produce application/pdf
// @Security BearerAuth
// @Param X-Tenant-ID header string false "Tenant UUID"
// @Param date_from query string false "Tanggal mulai (YYYY-MM-DD)"
// @Param date_to query string false "Tanggal akhir (YYYY-MM-DD)"
// @Param clinic_id query string false "Filter Clinic UUID"
// @Param status query string false "Filter status (REGISTERED/TTV_DONE/EXAMINED/COMPLETED)"
// @Success 200 {file} file
// @Failure 400,401,403 {object} response.APIResponse
// @Router /visits/report/pdf [get]
func (h *Handler) ExportVisitSummaryPDF(c *gin.Context) {
	tenantID := c.GetString(middleware.TenantIDContextKey)
	filter := VisitReportFilter{
		DateFrom: c.Query("date_from"),
		DateTo:   c.Query("date_to"),
		ClinicID: c.Query("clinic_id"),
		Status:   c.Query("status"),
	}
	pdfBytes, err := h.svc.GenerateVisitSummaryPDF(c.Request.Context(), tenantID, filter)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	if h.audit != nil {
		h.audit.Record(c.Request.Context(), tenantID, c.GetString(middleware.CorrelationIDContextKey),
			c.GetString(middleware.UserIDContextKey), c.GetString(middleware.UserRoleContextKey),
			"EXPORT_VISIT_REPORT_PDF", "visits", tenantID, c.ClientIP(), map[string]string{"status": filter.Status})
	}
	c.Header("Content-Disposition", "attachment; filename=\"laporan_kunjungan.pdf\"")
	c.Data(http.StatusOK, "application/pdf", pdfBytes)
}

// ExportVisitDetailPDF godoc
// @Summary Unduh resume medis kunjungan (PDF)
// @Tags Reports
// @Produce application/pdf
// @Security BearerAuth
// @Param X-Tenant-ID header string false "Tenant UUID"
// @Param id path string true "Visit UUID"
// @Success 200 {file} file
// @Failure 400,401,403,404 {object} response.APIResponse
// @Router /visits/{id}/report/pdf [get]
func (h *Handler) ExportVisitDetailPDF(c *gin.Context) {
	tenantID := c.GetString(middleware.TenantIDContextKey)
	visitID := c.Param("id")
	pdfBytes, err := h.svc.GenerateVisitDetailPDF(c.Request.Context(), tenantID, visitID)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	if h.audit != nil {
		h.audit.Record(c.Request.Context(), tenantID, c.GetString(middleware.CorrelationIDContextKey),
			c.GetString(middleware.UserIDContextKey), c.GetString(middleware.UserRoleContextKey),
			"EXPORT_VISIT_RESUME_PDF", "visits", visitID, c.ClientIP(), nil)
	}
	c.Header("Content-Disposition", "attachment; filename=\"resume_kunjungan_"+visitID+".pdf\"")
	c.Data(http.StatusOK, "application/pdf", pdfBytes)
}

func handleServiceError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrValidation):
		response.JSONError(c, http.StatusBadRequest, err.Error(), nil)
	case errors.Is(err, ErrNotFound):
		response.JSONError(c, http.StatusNotFound, err.Error(), nil)
	case errors.Is(err, ErrConflict):
		response.JSONError(c, http.StatusConflict, err.Error(), nil)
	case errors.Is(err, ErrInvalidState):
		response.JSONError(c, http.StatusUnprocessableEntity, err.Error(), nil)
	default:
		response.InternalError(c, "terjadi kesalahan internal server")
	}
}
