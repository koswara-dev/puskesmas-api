package medical

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
)

var (
	// ErrNotFound indicates the requested visit or reference was not found in the tenant.
	ErrNotFound = errors.New("data tidak ditemukan")
	// ErrConflict indicates duplicate registration/record or invalid state transition.
	ErrConflict = errors.New("konflik data atau status kunjungan")
	// ErrValidation indicates invalid business or physiological input.
	ErrValidation = errors.New("validasi input gagal")
	// ErrInvalidState indicates an operation is disallowed in the current visit state.
	ErrInvalidState = errors.New("transisi status kunjungan tidak valid")
)

// Service orchestrates the clinical workflow (visits, queues, TTV, diagnoses, prescriptions).
type Service struct {
	repo         Repository
	masterClient MasterClient
}

// NewService creates a new medical Service.
func NewService(repo Repository, masterClient MasterClient) *Service {
	return &Service{repo: repo, masterClient: masterClient}
}

// RegisterVisit validates master references via master-srv and atomically creates a visit + queue number.
func (s *Service) RegisterVisit(ctx context.Context, tenantID, corrID string, req CreateVisitRequest) (*VisitDetailResponse, error) {
	tUUID, err := uuid.Parse(tenantID)
	if err != nil {
		return nil, errors.Join(ErrValidation, errors.New("tenant_id harus UUID valid"))
	}
	pUUID, err := uuid.Parse(req.PatientID)
	if err != nil {
		return nil, errors.Join(ErrValidation, errors.New("patient_id harus UUID valid"))
	}
	cUUID, err := uuid.Parse(req.ClinicID)
	if err != nil {
		return nil, errors.Join(ErrValidation, errors.New("clinic_id harus UUID valid"))
	}
	dUUID, err := uuid.Parse(req.DoctorID)
	if err != nil {
		return nil, errors.Join(ErrValidation, errors.New("doctor_id harus UUID valid"))
	}

	visitDate, err := time.Parse("2006-01-02", req.VisitDate)
	if err != nil {
		return nil, errors.Join(ErrValidation, errors.New("format visit_date harus YYYY-MM-DD"))
	}

	if err := s.masterClient.ValidateVisitRefs(ctx, tenantID, corrID, req.PatientID, req.ClinicID, req.DoctorID); err != nil {
		return nil, err
	}

	v := &Visit{
		ID:        uuid.New(),
		TenantID:  tUUID,
		PatientID: pUUID,
		ClinicID:  cUUID,
		DoctorID:  dUUID,
		VisitDate: visitDate,
		Status:    VisitStatusRegistered,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	q, err := s.repo.RegisterVisitWithQueue(ctx, v)
	if err != nil {
		return nil, err
	}
	v.Queue = q

	res := ToVisitDetailResponse(v)
	return &res, nil
}

// RecordVitalSign validates physiological bounds and transitions visit REGISTERED -> TTV_DONE.
func (s *Service) RecordVitalSign(ctx context.Context, tenantID, visitID string, req RecordVitalSignRequest) (*VitalSignResponse, error) {
	if _, err := uuid.Parse(visitID); err != nil {
		return nil, errors.Join(ErrValidation, errors.New("format visit_id harus UUID valid"))
	}
	if err := validateVitalSignBounds(req); err != nil {
		return nil, errors.Join(ErrValidation, err)
	}

	visit, err := s.repo.FindVisitByID(ctx, tenantID, visitID)
	if err != nil {
		return nil, err
	}
	if visit.Status != VisitStatusRegistered {
		return nil, errors.Join(ErrInvalidState, errors.New("TTV hanya dapat dicatat saat status kunjungan REGISTERED"))
	}

	vs := &VitalSign{
		ID:             uuid.New(),
		VisitID:        visit.ID,
		ChiefComplaint: strings.TrimSpace(req.ChiefComplaint),
		SystolicBP:     req.SystolicBP,
		DiastolicBP:    req.DiastolicBP,
		TemperatureC:   req.TemperatureC,
		WeightKg:       req.WeightKg,
		HeightCm:       req.HeightCm,
		RecordedAt:     time.Now(),
	}
	if err := s.repo.RecordVitalSign(ctx, visit, vs); err != nil {
		return nil, err
	}

	return &VitalSignResponse{
		ID:             vs.ID.String(),
		ChiefComplaint: vs.ChiefComplaint,
		SystolicBP:     vs.SystolicBP,
		DiastolicBP:    vs.DiastolicBP,
		TemperatureC:   vs.TemperatureC,
		WeightKg:       vs.WeightKg,
		HeightCm:       vs.HeightCm,
		RecordedAt:     vs.RecordedAt,
	}, nil
}

// CreateDiagnosis requires visit status TTV_DONE and transitions it to EXAMINED.
func (s *Service) CreateDiagnosis(ctx context.Context, tenantID, visitID string, req CreateDiagnosisRequest) (*DiagnosisResponse, error) {
	if _, err := uuid.Parse(visitID); err != nil {
		return nil, errors.Join(ErrValidation, errors.New("format visit_id harus UUID valid"))
	}
	dUUID, err := uuid.Parse(req.DoctorID)
	if err != nil {
		return nil, errors.Join(ErrValidation, errors.New("doctor_id harus UUID valid"))
	}

	visit, err := s.repo.FindVisitByID(ctx, tenantID, visitID)
	if err != nil {
		return nil, err
	}
	if visit.Status != VisitStatusTTVDone {
		return nil, errors.Join(ErrInvalidState, errors.New("pemeriksaan TTV belum dilakukan"))
	}

	d := &Diagnosis{
		ID:             uuid.New(),
		VisitID:        visit.ID,
		DoctorID:       dUUID,
		Anamnesis:      strings.TrimSpace(req.Anamnesis),
		ICD10Code:      strings.ToUpper(strings.TrimSpace(req.ICD10Code)),
		DiagnosisNotes: strings.TrimSpace(req.DiagnosisNotes),
		ActionPlan:     strings.TrimSpace(req.ActionPlan),
		CreatedAt:      time.Now(),
	}
	if err := s.repo.CreateDiagnosis(ctx, visit, d); err != nil {
		return nil, err
	}

	return &DiagnosisResponse{
		ID:             d.ID.String(),
		DoctorID:       d.DoctorID.String(),
		Anamnesis:      d.Anamnesis,
		ICD10Code:      d.ICD10Code,
		DiagnosisNotes: d.DiagnosisNotes,
		ActionPlan:     d.ActionPlan,
		CreatedAt:      d.CreatedAt,
	}, nil
}

// CreatePrescription requires visit status EXAMINED and at least 1 item with quantity > 0.
func (s *Service) CreatePrescription(ctx context.Context, tenantID, visitID string, req CreatePrescriptionRequest) (*PrescriptionResponse, error) {
	if _, err := uuid.Parse(visitID); err != nil {
		return nil, errors.Join(ErrValidation, errors.New("format visit_id harus UUID valid"))
	}
	dUUID, err := uuid.Parse(req.DoctorID)
	if err != nil {
		return nil, errors.Join(ErrValidation, errors.New("doctor_id harus UUID valid"))
	}
	if len(req.Items) == 0 {
		return nil, errors.Join(ErrValidation, errors.New("resep wajib memiliki minimal 1 item obat"))
	}
	for _, it := range req.Items {
		if it.Quantity <= 0 {
			return nil, errors.Join(ErrValidation, errors.New("quantity obat harus lebih dari 0"))
		}
	}

	visit, err := s.repo.FindVisitByID(ctx, tenantID, visitID)
	if err != nil {
		return nil, err
	}
	if visit.Status != VisitStatusExamined {
		return nil, errors.Join(ErrInvalidState, errors.New("resep hanya dapat dibuat setelah diagnosis dokter (status EXAMINED)"))
	}

	pID := uuid.New()
	items := make([]PrescriptionItem, 0, len(req.Items))
	itemResponses := make([]PrescriptionItemResponse, 0, len(req.Items))
	for _, it := range req.Items {
		itemID := uuid.New()
		item := PrescriptionItem{
			ID:             itemID,
			PrescriptionID: pID,
			MedicineName:   strings.TrimSpace(it.MedicineName),
			Dosage:         strings.TrimSpace(it.Dosage),
			Frequency:      strings.TrimSpace(it.Frequency),
			Quantity:       it.Quantity,
			Instructions:   strings.TrimSpace(it.Instructions),
		}
		items = append(items, item)
		itemResponses = append(itemResponses, PrescriptionItemResponse{
			ID:           itemID.String(),
			MedicineName: item.MedicineName,
			Dosage:       item.Dosage,
			Frequency:    item.Frequency,
			Quantity:     item.Quantity,
			Instructions: item.Instructions,
		})
	}

	p := &Prescription{
		ID:        pID,
		VisitID:   visit.ID,
		DoctorID:  dUUID,
		Status:    "ISSUED",
		Notes:     strings.TrimSpace(req.Notes),
		Items:     items,
		CreatedAt: time.Now(),
	}
	if err := s.repo.CreatePrescription(ctx, p); err != nil {
		return nil, err
	}

	return &PrescriptionResponse{
		ID:        p.ID.String(),
		DoctorID:  p.DoctorID.String(),
		Status:    p.Status,
		Notes:     p.Notes,
		Items:     itemResponses,
		CreatedAt: p.CreatedAt,
	}, nil
}

// DispensePrescription transitions prescription ISSUED -> DISPENSED and visit EXAMINED -> COMPLETED.
func (s *Service) DispensePrescription(ctx context.Context, tenantID, visitID string) (*PrescriptionResponse, error) {
	if _, err := uuid.Parse(visitID); err != nil {
		return nil, errors.Join(ErrValidation, errors.New("format visit_id harus UUID valid"))
	}

	visit, err := s.repo.FindVisitByID(ctx, tenantID, visitID)
	if err != nil {
		return nil, err
	}
	if visit.Status == VisitStatusCompleted {
		return nil, errors.Join(ErrConflict, errors.New("resep sudah diserahkan ke pasien"))
	}
	if visit.Status != VisitStatusExamined {
		return nil, errors.Join(ErrInvalidState, errors.New("resep hanya dapat diserahkan setelah pemeriksaan dokter (status EXAMINED)"))
	}

	p, err := s.repo.DispensePrescription(ctx, visit)
	if err != nil {
		return nil, err
	}

	itemResponses := make([]PrescriptionItemResponse, 0, len(p.Items))
	for _, it := range p.Items {
		itemResponses = append(itemResponses, PrescriptionItemResponse{
			ID:           it.ID.String(),
			MedicineName: it.MedicineName,
			Dosage:       it.Dosage,
			Frequency:    it.Frequency,
			Quantity:     it.Quantity,
			Instructions: it.Instructions,
		})
	}
	return &PrescriptionResponse{
		ID:        p.ID.String(),
		DoctorID:  p.DoctorID.String(),
		Status:    p.Status,
		Notes:     p.Notes,
		Items:     itemResponses,
		CreatedAt: p.CreatedAt,
	}, nil
}

// GetVisitDetail retrieves a visit and its clinical records scoped to the tenant.
func (s *Service) GetVisitDetail(ctx context.Context, tenantID, visitID string) (*VisitDetailResponse, error) {
	if _, err := uuid.Parse(visitID); err != nil {
		return nil, errors.Join(ErrValidation, errors.New("format visit_id harus UUID valid"))
	}
	v, err := s.repo.FindVisitDetail(ctx, tenantID, visitID)
	if err != nil {
		return nil, err
	}
	res := ToVisitDetailResponse(v)
	return &res, nil
}

// GenerateVisitSummaryPDF builds a tenant-scoped visit summary PDF for optional date/clinic/status filters.
func (s *Service) GenerateVisitSummaryPDF(ctx context.Context, tenantID string, filter VisitReportFilter) ([]byte, error) {
	if _, err := uuid.Parse(tenantID); err != nil {
		return nil, errors.Join(ErrValidation, errors.New("tenant_id harus UUID valid"))
	}
	if filter.ClinicID != "" {
		if _, err := uuid.Parse(filter.ClinicID); err != nil {
			return nil, errors.Join(ErrValidation, errors.New("clinic_id harus UUID valid"))
		}
	}
	if filter.DateFrom != "" {
		if _, err := time.Parse("2006-01-02", filter.DateFrom); err != nil {
			return nil, errors.Join(ErrValidation, errors.New("date_from harus berformat YYYY-MM-DD"))
		}
	}
	if filter.DateTo != "" {
		if _, err := time.Parse("2006-01-02", filter.DateTo); err != nil {
			return nil, errors.Join(ErrValidation, errors.New("date_to harus berformat YYYY-MM-DD"))
		}
	}
	visits, err := s.repo.ListVisitsForReport(ctx, tenantID, filter)
	if err != nil {
		return nil, err
	}
	return BuildVisitSummaryPDF(tenantID, filter, visits)
}

// GenerateVisitDetailPDF builds a medical resume PDF for a single visit in the tenant.
func (s *Service) GenerateVisitDetailPDF(ctx context.Context, tenantID, visitID string) ([]byte, error) {
	if _, err := uuid.Parse(visitID); err != nil {
		return nil, errors.Join(ErrValidation, errors.New("format visit_id harus UUID valid"))
	}
	v, err := s.repo.FindVisitDetail(ctx, tenantID, visitID)
	if err != nil {
		return nil, err
	}
	return BuildVisitDetailPDF(v)
}

func validateVitalSignBounds(req RecordVitalSignRequest) error {
	if req.SystolicBP < 40 || req.SystolicBP > 300 {
		return errors.New("nilai systolic_bp di luar batas fisiologis (40..300)")
	}
	if req.DiastolicBP < 20 || req.DiastolicBP > 200 {
		return errors.New("nilai diastolic_bp di luar batas fisiologis (20..200)")
	}
	if req.TemperatureC < 30.0 || req.TemperatureC > 45.0 {
		return errors.New("nilai temperature_c di luar batas fisiologis (30.0..45.0)")
	}
	if req.WeightKg <= 0 || req.WeightKg > 500 {
		return errors.New("nilai weight_kg di luar batas fisiologis (0..500)")
	}
	if req.HeightCm <= 0 || req.HeightCm > 300 {
		return errors.New("nilai height_cm di luar batas fisiologis (0..300)")
	}
	return nil
}
