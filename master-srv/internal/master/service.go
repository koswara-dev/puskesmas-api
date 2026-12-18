package master

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"master-srv/pkg/validator"
)

var (
	// ErrNotFound indicates the requested record does not exist within the tenant.
	ErrNotFound = errors.New("data tidak ditemukan")
	// ErrConflict indicates a unique constraint violation within the tenant.
	ErrConflict = errors.New("data sudah terdaftar")
	// ErrValidation indicates invalid business or format input.
	ErrValidation = errors.New("validasi input gagal")
)

// Service orchestrates tenant-isolated business logic for Master Data.
type Service struct {
	patients PatientRepository
	clinics  ClinicRepository
	doctors  DoctorRepository
}

// NewService creates a new Master Data Service.
func NewService(p PatientRepository, c ClinicRepository, d DoctorRepository) *Service {
	return &Service{patients: p, clinics: c, doctors: d}
}

// CreatePatient validates input, checks duplicate NIK per tenant, and persists a new patient.
func (s *Service) CreatePatient(ctx context.Context, tenantID string, req CreatePatientRequest) (*PatientResponse, error) {
	tUUID, err := uuid.Parse(tenantID)
	if err != nil {
		return nil, errors.Join(ErrValidation, errors.New("tenant_id harus UUID valid"))
	}
	if err := validator.ValidateNIK(req.NIK); err != nil {
		return nil, errors.Join(ErrValidation, err)
	}

	birthDate, err := time.Parse("2006-01-02", req.BirthDate)
	if err != nil {
		return nil, errors.Join(ErrValidation, errors.New("format birth_date harus YYYY-MM-DD"))
	}

	existing, err := s.patients.FindByNIK(ctx, tenantID, req.NIK)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	if existing != nil {
		return nil, errors.Join(ErrConflict, errors.New("NIK sudah terdaftar pada Puskesmas ini"))
	}

	p := &Patient{
		ID:        uuid.New(),
		TenantID:  tUUID,
		NIK:       req.NIK,
		FullName:  strings.TrimSpace(req.FullName),
		BirthDate: birthDate,
		Gender:    req.Gender,
		Phone:     strings.TrimSpace(req.Phone),
		Address:   strings.TrimSpace(req.Address),
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	if err := s.patients.Create(ctx, p); err != nil {
		return nil, err
	}
	res := ToPatientResponse(p)
	return &res, nil
}

// SearchPatientByNIK finds a patient by 16-digit NIK within the tenant.
func (s *Service) SearchPatientByNIK(ctx context.Context, tenantID, nik string) (*PatientResponse, error) {
	if err := validator.ValidateNIK(nik); err != nil {
		return nil, errors.Join(ErrValidation, err)
	}
	p, err := s.patients.FindByNIK(ctx, tenantID, nik)
	if err != nil {
		return nil, err
	}
	res := ToPatientResponse(p)
	return &res, nil
}

// GetPatientByID retrieves a patient by UUID within the tenant.
func (s *Service) GetPatientByID(ctx context.Context, tenantID, id string) (*PatientResponse, error) {
	if _, err := uuid.Parse(id); err != nil {
		return nil, errors.Join(ErrValidation, errors.New("format id pasien harus UUID valid"))
	}
	p, err := s.patients.FindByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	res := ToPatientResponse(p)
	return &res, nil
}

// ListPatients returns paginated patient DTOs scoped to the tenant.
func (s *Service) ListPatients(ctx context.Context, tenantID string, page, limit int, keyword string) ([]PatientResponse, int64, error) {
	rows, total, err := s.patients.List(ctx, tenantID, page, limit, strings.TrimSpace(keyword))
	if err != nil {
		return nil, 0, err
	}
	result := make([]PatientResponse, 0, len(rows))
	for i := range rows {
		result = append(result, ToPatientResponse(&rows[i]))
	}
	return result, total, nil
}

// UpdatePatient updates an existing patient within the tenant.
func (s *Service) UpdatePatient(ctx context.Context, tenantID, id string, req UpdatePatientRequest) (*PatientResponse, error) {
	if _, err := uuid.Parse(id); err != nil {
		return nil, errors.Join(ErrValidation, errors.New("format id pasien harus UUID valid"))
	}
	p, err := s.patients.FindByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}

	if req.NIK != "" && req.NIK != p.NIK {
		if err := validator.ValidateNIK(req.NIK); err != nil {
			return nil, errors.Join(ErrValidation, err)
		}
		dup, err := s.patients.FindByNIK(ctx, tenantID, req.NIK)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return nil, err
		}
		if dup != nil && dup.ID != p.ID {
			return nil, errors.Join(ErrConflict, errors.New("NIK sudah digunakan pasien lain"))
		}
		p.NIK = req.NIK
	}

	birthDate, err := time.Parse("2006-01-02", req.BirthDate)
	if err != nil {
		return nil, errors.Join(ErrValidation, errors.New("format birth_date harus YYYY-MM-DD"))
	}

	p.FullName = strings.TrimSpace(req.FullName)
	p.BirthDate = birthDate
	p.Gender = req.Gender
	p.Phone = strings.TrimSpace(req.Phone)
	p.Address = strings.TrimSpace(req.Address)
	p.UpdatedAt = time.Now()

	if err := s.patients.Update(ctx, p); err != nil {
		return nil, err
	}
	res := ToPatientResponse(p)
	return &res, nil
}

// ValidateBPJS validates NIK, BPJS number, and gender and returns a masked BPJS number.
func (s *Service) ValidateBPJS(req ValidateBPJSRequest) (*ValidateBPJSResponse, error) {
	if err := validator.ValidateNIK(req.NIK); err != nil {
		return nil, errors.Join(ErrValidation, err)
	}
	if err := validator.ValidateBPJSNumber(req.NoBPJS); err != nil {
		return nil, errors.Join(ErrValidation, err)
	}
	if err := validator.ValidateGender(req.Gender); err != nil {
		return nil, errors.Join(ErrValidation, err)
	}
	return &ValidateBPJSResponse{
		Valid:        true,
		NoBPJSMasked: validator.MaskBPJSNumber(req.NoBPJS),
		Gender:       req.Gender,
	}, nil
}

// CreateClinic creates a new clinic (Poli) with unique code per tenant.
func (s *Service) CreateClinic(ctx context.Context, tenantID string, req CreateClinicRequest) (*ClinicResponse, error) {
	tUUID, err := uuid.Parse(tenantID)
	if err != nil {
		return nil, errors.Join(ErrValidation, errors.New("tenant_id harus UUID valid"))
	}
	code := strings.ToUpper(strings.TrimSpace(req.Code))
	existing, err := s.clinics.FindByCode(ctx, tenantID, code)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	if existing != nil {
		return nil, errors.Join(ErrConflict, errors.New("kode poli sudah terdaftar pada Puskesmas ini"))
	}

	c := &Clinic{
		ID:          uuid.New(),
		TenantID:    tUUID,
		Code:        code,
		Name:        strings.TrimSpace(req.Name),
		Description: strings.TrimSpace(req.Description),
		IsActive:    true,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}
	if err := s.clinics.Create(ctx, c); err != nil {
		return nil, err
	}
	return &ClinicResponse{
		ID:          c.ID.String(),
		Code:        c.Code,
		Name:        c.Name,
		Description: c.Description,
		IsActive:    c.IsActive,
	}, nil
}

// ListClinics returns paginated clinics scoped to the tenant.
func (s *Service) ListClinics(ctx context.Context, tenantID string, page, limit int) ([]ClinicResponse, int64, error) {
	rows, total, err := s.clinics.List(ctx, tenantID, page, limit)
	if err != nil {
		return nil, 0, err
	}
	result := make([]ClinicResponse, 0, len(rows))
	for _, c := range rows {
		result = append(result, ClinicResponse{
			ID:          c.ID.String(),
			Code:        c.Code,
			Name:        c.Name,
			Description: c.Description,
			IsActive:    c.IsActive,
		})
	}
	return result, total, nil
}

// CreateDoctor verifies clinic existence in the tenant and registers a new doctor.
func (s *Service) CreateDoctor(ctx context.Context, tenantID string, req CreateDoctorRequest) (*DoctorResponse, error) {
	tUUID, err := uuid.Parse(tenantID)
	if err != nil {
		return nil, errors.Join(ErrValidation, errors.New("tenant_id harus UUID valid"))
	}
	cUUID, err := uuid.Parse(req.ClinicID)
	if err != nil {
		return nil, errors.Join(ErrValidation, errors.New("clinic_id harus UUID valid"))
	}

	if _, err := s.clinics.FindByID(ctx, tenantID, req.ClinicID); err != nil {
		return nil, err
	}

	sip := strings.TrimSpace(req.SIPNumber)
	existing, err := s.doctors.FindBySIP(ctx, tenantID, sip)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	if existing != nil {
		return nil, errors.Join(ErrConflict, errors.New("nomor SIP dokter sudah terdaftar"))
	}

	d := &Doctor{
		ID:             uuid.New(),
		TenantID:       tUUID,
		ClinicID:       cUUID,
		SIPNumber:      sip,
		FullName:       strings.TrimSpace(req.FullName),
		Specialization: strings.TrimSpace(req.Specialization),
		IsActive:       true,
		CreatedAt:      time.Now(),
		UpdatedAt:      time.Now(),
	}
	if err := s.doctors.Create(ctx, d); err != nil {
		return nil, err
	}
	return &DoctorResponse{
		ID:             d.ID.String(),
		ClinicID:       d.ClinicID.String(),
		SIPNumber:      d.SIPNumber,
		FullName:       d.FullName,
		Specialization: d.Specialization,
		IsActive:       d.IsActive,
	}, nil
}

// ListDoctors returns paginated doctors scoped to the tenant and optionally filtered by clinic_id.
func (s *Service) ListDoctors(ctx context.Context, tenantID string, page, limit int, clinicID string) ([]DoctorResponse, int64, error) {
	if clinicID != "" {
		if _, err := uuid.Parse(clinicID); err != nil {
			return nil, 0, errors.Join(ErrValidation, errors.New("format clinic_id harus UUID valid"))
		}
	}
	rows, total, err := s.doctors.List(ctx, tenantID, page, limit, clinicID)
	if err != nil {
		return nil, 0, err
	}
	result := make([]DoctorResponse, 0, len(rows))
	for _, d := range rows {
		result = append(result, DoctorResponse{
			ID:             d.ID.String(),
			ClinicID:       d.ClinicID.String(),
			SIPNumber:      d.SIPNumber,
			FullName:       d.FullName,
			Specialization: d.Specialization,
			IsActive:       d.IsActive,
		})
	}
	return result, total, nil
}

// ValidateVisitRefs verifies that patient, clinic, and doctor exist within the tenant and doctor belongs to clinic.
func (s *Service) ValidateVisitRefs(ctx context.Context, tenantID string, req ValidateVisitRefsRequest) (*ValidateVisitRefsResponse, error) {
	if _, err := s.patients.FindByID(ctx, tenantID, req.PatientID); err != nil {
		return nil, err
	}
	if _, err := s.clinics.FindByID(ctx, tenantID, req.ClinicID); err != nil {
		return nil, err
	}
	doc, err := s.doctors.FindByID(ctx, tenantID, req.DoctorID)
	if err != nil {
		return nil, err
	}
	if doc.ClinicID.String() != req.ClinicID {
		return nil, errors.Join(ErrValidation, errors.New("dokter tidak terdaftar pada poli yang dipilih"))
	}
	return &ValidateVisitRefsResponse{Valid: true}, nil
}
