package master

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

type mockPatientRepo struct {
	patients map[string]Patient
}

func newMockPatientRepo() *mockPatientRepo {
	return &mockPatientRepo{patients: make(map[string]Patient)}
}

func (m *mockPatientRepo) Create(_ context.Context, p *Patient) error {
	m.patients[p.ID.String()] = *p
	return nil
}

func (m *mockPatientRepo) FindByID(_ context.Context, tenantID, id string) (*Patient, error) {
	p, ok := m.patients[id]
	if !ok || p.TenantID.String() != tenantID {
		return nil, ErrNotFound
	}
	return &p, nil
}

func (m *mockPatientRepo) FindByNIK(_ context.Context, tenantID, nik string) (*Patient, error) {
	for _, p := range m.patients {
		if p.TenantID.String() == tenantID && p.NIK == nik {
			copyP := p
			return &copyP, nil
		}
	}
	return nil, ErrNotFound
}

func (m *mockPatientRepo) UpsertPatientsBatch(_ context.Context, patients []Patient) (int64, error) {
	var count int64
	for _, p := range patients {
		m.patients[p.ID.String()] = p
		count++
	}
	return count, nil
}

func (m *mockPatientRepo) List(_ context.Context, tenantID string, page, limit int, _ string) ([]Patient, int64, error) {
	var out []Patient
	for _, p := range m.patients {
		if p.TenantID.String() == tenantID {
			out = append(out, p)
		}
	}
	total := int64(len(out))
	start := (page - 1) * limit
	if start >= len(out) {
		return []Patient{}, total, nil
	}
	end := start + limit
	if end > len(out) {
		end = len(out)
	}
	return out[start:end], total, nil
}

func (m *mockPatientRepo) Update(_ context.Context, p *Patient) error {
	m.patients[p.ID.String()] = *p
	return nil
}

type mockClinicRepo struct {
	clinics map[string]Clinic
}

func newMockClinicRepo() *mockClinicRepo {
	return &mockClinicRepo{clinics: make(map[string]Clinic)}
}

func (m *mockClinicRepo) Create(_ context.Context, c *Clinic) error {
	m.clinics[c.ID.String()] = *c
	return nil
}

func (m *mockClinicRepo) FindByID(_ context.Context, tenantID, id string) (*Clinic, error) {
	c, ok := m.clinics[id]
	if !ok || c.TenantID.String() != tenantID {
		return nil, ErrNotFound
	}
	return &c, nil
}

func (m *mockClinicRepo) FindByCode(_ context.Context, tenantID, code string) (*Clinic, error) {
	for _, c := range m.clinics {
		if c.TenantID.String() == tenantID && c.Code == code {
			copyC := c
			return &copyC, nil
		}
	}
	return nil, ErrNotFound
}

func (m *mockClinicRepo) List(_ context.Context, tenantID string, _, _ int) ([]Clinic, int64, error) {
	var out []Clinic
	for _, c := range m.clinics {
		if c.TenantID.String() == tenantID {
			out = append(out, c)
		}
	}
	return out, int64(len(out)), nil
}

type mockDoctorRepo struct {
	doctors map[string]Doctor
}

func newMockDoctorRepo() *mockDoctorRepo {
	return &mockDoctorRepo{doctors: make(map[string]Doctor)}
}

func (m *mockDoctorRepo) Create(_ context.Context, d *Doctor) error {
	m.doctors[d.ID.String()] = *d
	return nil
}

func (m *mockDoctorRepo) FindByID(_ context.Context, tenantID, id string) (*Doctor, error) {
	d, ok := m.doctors[id]
	if !ok || d.TenantID.String() != tenantID {
		return nil, ErrNotFound
	}
	return &d, nil
}

func (m *mockDoctorRepo) FindBySIP(_ context.Context, tenantID, sip string) (*Doctor, error) {
	for _, d := range m.doctors {
		if d.TenantID.String() == tenantID && d.SIPNumber == sip {
			copyD := d
			return &copyD, nil
		}
	}
	return nil, ErrNotFound
}

func (m *mockDoctorRepo) List(_ context.Context, tenantID string, _, _ int, clinicID string) ([]Doctor, int64, error) {
	var out []Doctor
	for _, d := range m.doctors {
		if d.TenantID.String() == tenantID && (clinicID == "" || d.ClinicID.String() == clinicID) {
			out = append(out, d)
		}
	}
	return out, int64(len(out)), nil
}

func TestServiceCreateAndDuplicatePatient(t *testing.T) {
	svc := NewService(newMockPatientRepo(), newMockClinicRepo(), newMockDoctorRepo())
	ctx := context.Background()
	tenantA := uuid.NewString()
	tenantB := uuid.NewString()

	req := CreatePatientRequest{
		NIK:       "3201010101900001",
		FullName:  "Budi Santoso",
		BirthDate: "1990-01-01",
		Gender:    "L",
	}

	res, err := svc.CreatePatient(ctx, tenantA, req)
	if err != nil {
		t.Fatalf("CreatePatient() unexpected error: %v", err)
	}
	if res.NIKMasked != "3201********0001" {
		t.Fatalf("NIKMasked = %q, want 3201********0001", res.NIKMasked)
	}

	if _, err := svc.CreatePatient(ctx, tenantA, req); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate NIK same tenant err = %v, want ErrConflict", err)
	}

	if _, err := svc.CreatePatient(ctx, tenantB, req); err != nil {
		t.Fatalf("same NIK different tenant should succeed, got %v", err)
	}

	if _, err := svc.GetPatientByID(ctx, tenantB, res.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-tenant GetPatientByID err = %v, want ErrNotFound", err)
	}
}

func TestServiceCreateDoctorRequiresClinicInTenant(t *testing.T) {
	pRepo := newMockPatientRepo()
	cRepo := newMockClinicRepo()
	dRepo := newMockDoctorRepo()
	svc := NewService(pRepo, cRepo, dRepo)
	ctx := context.Background()
	tenantID := uuid.NewString()

	_, err := svc.CreateDoctor(ctx, tenantID, CreateDoctorRequest{
		ClinicID:       uuid.NewString(),
		SIPNumber:      "SIP-001",
		FullName:       "dr. Ahmad",
		Specialization: "Umum",
	})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("CreateDoctor with missing clinic err = %v, want ErrNotFound", err)
	}

	clinic, err := svc.CreateClinic(ctx, tenantID, CreateClinicRequest{
		Code: "POLI-UMUM",
		Name: "Poli Umum",
	})
	if err != nil {
		t.Fatalf("CreateClinic unexpected error: %v", err)
	}

	doc, err := svc.CreateDoctor(ctx, tenantID, CreateDoctorRequest{
		ClinicID:       clinic.ID,
		SIPNumber:      "SIP-001",
		FullName:       "dr. Ahmad",
		Specialization: "Umum",
	})
	if err != nil {
		t.Fatalf("CreateDoctor unexpected error: %v", err)
	}
	if doc.ClinicID != clinic.ID {
		t.Fatalf("doc.ClinicID = %s, want %s", doc.ClinicID, clinic.ID)
	}
}
