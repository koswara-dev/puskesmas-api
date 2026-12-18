package route

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"master-srv/internal/master"
	"master-srv/pkg/middleware"
)

type memPatientRepo struct {
	mu   sync.RWMutex
	rows map[string]master.Patient
}

func newMemPatientRepo() *memPatientRepo {
	return &memPatientRepo{rows: make(map[string]master.Patient)}
}

func (m *memPatientRepo) Create(_ context.Context, p *master.Patient) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rows[p.ID.String()] = *p
	return nil
}

func (m *memPatientRepo) FindByID(_ context.Context, tenantID, id string) (*master.Patient, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	p, ok := m.rows[id]
	if !ok || p.TenantID.String() != tenantID {
		return nil, master.ErrNotFound
	}
	return &p, nil
}

func (m *memPatientRepo) FindByNIK(_ context.Context, tenantID, nik string) (*master.Patient, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, p := range m.rows {
		if p.TenantID.String() == tenantID && p.NIK == nik {
			copyP := p
			return &copyP, nil
		}
	}
	return nil, master.ErrNotFound
}

func (m *memPatientRepo) UpsertPatientsBatch(_ context.Context, patients []master.Patient) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var count int64
	for _, p := range patients {
		m.rows[p.ID.String()] = p
		count++
	}
	return count, nil
}

func (m *memPatientRepo) List(_ context.Context, tenantID string, page, limit int, _ string) ([]master.Patient, int64, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var filtered []master.Patient
	for _, p := range m.rows {
		if p.TenantID.String() == tenantID {
			filtered = append(filtered, p)
		}
	}
	total := int64(len(filtered))
	start := (page - 1) * limit
	if start >= len(filtered) {
		return []master.Patient{}, total, nil
	}
	end := start + limit
	if end > len(filtered) {
		end = len(filtered)
	}
	return filtered[start:end], total, nil
}

func (m *memPatientRepo) Update(_ context.Context, p *master.Patient) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rows[p.ID.String()] = *p
	return nil
}

type memClinicRepo struct {
	mu   sync.RWMutex
	rows map[string]master.Clinic
}

func newMemClinicRepo() *memClinicRepo {
	return &memClinicRepo{rows: make(map[string]master.Clinic)}
}

func (m *memClinicRepo) Create(_ context.Context, c *master.Clinic) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rows[c.ID.String()] = *c
	return nil
}

func (m *memClinicRepo) FindByID(_ context.Context, tenantID, id string) (*master.Clinic, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	c, ok := m.rows[id]
	if !ok || c.TenantID.String() != tenantID {
		return nil, master.ErrNotFound
	}
	return &c, nil
}

func (m *memClinicRepo) FindByCode(_ context.Context, tenantID, code string) (*master.Clinic, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, c := range m.rows {
		if c.TenantID.String() == tenantID && c.Code == code {
			copyC := c
			return &copyC, nil
		}
	}
	return nil, master.ErrNotFound
}

func (m *memClinicRepo) List(_ context.Context, tenantID string, _, _ int) ([]master.Clinic, int64, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []master.Clinic
	for _, c := range m.rows {
		if c.TenantID.String() == tenantID {
			out = append(out, c)
		}
	}
	return out, int64(len(out)), nil
}

type memDoctorRepo struct {
	mu   sync.RWMutex
	rows map[string]master.Doctor
}

func newMemDoctorRepo() *memDoctorRepo {
	return &memDoctorRepo{rows: make(map[string]master.Doctor)}
}

func (m *memDoctorRepo) Create(_ context.Context, d *master.Doctor) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rows[d.ID.String()] = *d
	return nil
}

func (m *memDoctorRepo) FindByID(_ context.Context, tenantID, id string) (*master.Doctor, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	d, ok := m.rows[id]
	if !ok || d.TenantID.String() != tenantID {
		return nil, master.ErrNotFound
	}
	return &d, nil
}

func (m *memDoctorRepo) FindBySIP(_ context.Context, tenantID, sip string) (*master.Doctor, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, d := range m.rows {
		if d.TenantID.String() == tenantID && d.SIPNumber == sip {
			copyD := d
			return &copyD, nil
		}
	}
	return nil, master.ErrNotFound
}

func (m *memDoctorRepo) List(_ context.Context, tenantID string, _, _ int, clinicID string) ([]master.Doctor, int64, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []master.Doctor
	for _, d := range m.rows {
		if d.TenantID.String() == tenantID && (clinicID == "" || d.ClinicID.String() == clinicID) {
			out = append(out, d)
		}
	}
	return out, int64(len(out)), nil
}

type mockAuthClient struct {
	tenantID string
}

func (m *mockAuthClient) ValidateToken(_ context.Context, _, token, requestedTenant string) (*middleware.TokenInfo, error) {
	if requestedTenant != "" && requestedTenant != m.tenantID {
		return nil, status.Error(codes.PermissionDenied, "akses ditolak: tenant tidak sesuai dengan token")
	}
	switch token {
	case "token-admin":
		return &middleware.TokenInfo{UserID: uuid.NewString(), Role: "ADMIN", TenantID: m.tenantID}, nil
	case "token-reg":
		return &middleware.TokenInfo{UserID: uuid.NewString(), Role: "REGISTRATION", TenantID: m.tenantID}, nil
	case "token-nurse":
		return &middleware.TokenInfo{UserID: uuid.NewString(), Role: "NURSE", TenantID: m.tenantID}, nil
	case "token-doctor":
		return &middleware.TokenInfo{UserID: uuid.NewString(), Role: "DOCTOR", TenantID: m.tenantID}, nil
	case "token-pharm":
		return &middleware.TokenInfo{UserID: uuid.NewString(), Role: "PHARMACIST", TenantID: m.tenantID}, nil
	default:
		return nil, status.Error(codes.Unauthenticated, "token tidak valid")
	}
}

func newTestRouter() (*gin.Engine, string) {
	gin.SetMode(gin.TestMode)
	tenantID := "11111111-1111-1111-1111-111111111101"
	pRepo := newMemPatientRepo()
	cRepo := newMemClinicRepo()
	dRepo := newMemDoctorRepo()

	_ = pRepo.Create(context.Background(), &master.Patient{
		ID:        uuid.MustParse("55555555-5555-5555-5555-555555555501"),
		TenantID:  uuid.MustParse(tenantID),
		NIK:       "3201010101900001",
		FullName:  "Budi Santoso",
		BirthDate: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC),
		Gender:    "L",
	})

	svc := master.NewService(pRepo, cRepo, dRepo)
	handler := master.NewHandler(svc)
	return NewRouter(handler, &mockAuthClient{tenantID: tenantID}, zap.NewNop()), tenantID
}

func TestMasterRBACMatrix(t *testing.T) {
	router, tenantA := newTestRouter()
	tenantB := "11111111-1111-1111-1111-111111111102"

	tests := []struct {
		name     string
		method   string
		path     string
		body     string
		token    string
		tenantID string
		wantCode int
	}{
		{name: "health_public", method: http.MethodGet, path: "/api/v1/health", wantCode: http.StatusOK},
		{name: "patients_no_token_401", method: http.MethodGet, path: "/api/v1/patients", wantCode: http.StatusUnauthorized},
		{name: "patients_cross_tenant_403", method: http.MethodGet, path: "/api/v1/patients", token: "token-admin", tenantID: tenantB, wantCode: http.StatusForbidden},
		{name: "patients_read_nurse_200", method: http.MethodGet, path: "/api/v1/patients", token: "token-nurse", tenantID: tenantA, wantCode: http.StatusOK},
		{name: "patients_read_pharm_403", method: http.MethodGet, path: "/api/v1/patients", token: "token-pharm", tenantID: tenantA, wantCode: http.StatusForbidden},
		{name: "patients_create_reg_201", method: http.MethodPost, path: "/api/v1/patients", body: `{"nik":"3201010202950002","full_name":"Siti Aminah","birth_date":"1995-02-02","gender":"P"}`, token: "token-reg", tenantID: tenantA, wantCode: http.StatusCreated},
		{name: "patients_create_doctor_403", method: http.MethodPost, path: "/api/v1/patients", body: `{"nik":"3201010202950003","full_name":"Test","birth_date":"1995-02-02","gender":"P"}`, token: "token-doctor", tenantID: tenantA, wantCode: http.StatusForbidden},
		{name: "clinics_create_admin_201", method: http.MethodPost, path: "/api/v1/clinics", body: `{"code":"POLI-UMUM","name":"Poli Umum"}`, token: "token-admin", tenantID: tenantA, wantCode: http.StatusCreated},
		{name: "clinics_create_reg_403", method: http.MethodPost, path: "/api/v1/clinics", body: `{"code":"POLI-GIGI","name":"Poli Gigi"}`, token: "token-reg", tenantID: tenantA, wantCode: http.StatusForbidden},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var bodyReader *bytes.Reader
			if tc.body != "" {
				bodyReader = bytes.NewReader([]byte(tc.body))
			} else {
				bodyReader = bytes.NewReader(nil)
			}
			req := httptest.NewRequest(tc.method, tc.path, bodyReader)
			if tc.body != "" {
				req.Header.Set("Content-Type", "application/json")
			}
			if tc.token != "" {
				req.Header.Set("Authorization", "Bearer "+tc.token)
			}
			if tc.tenantID != "" {
				req.Header.Set(middleware.TenantIDHeader, tc.tenantID)
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			assert.Equal(t, tc.wantCode, rec.Code, rec.Body.String())
		})
	}
}
