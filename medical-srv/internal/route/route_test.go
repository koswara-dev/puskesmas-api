package route

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"medical-srv/internal/medical"
	"medical-srv/pkg/middleware"
	"medical-srv/pkg/response"
)

type memRepo struct {
	mu     sync.RWMutex
	visits map[string]medical.Visit
}

func newMemRepo() *memRepo {
	return &memRepo{visits: make(map[string]medical.Visit)}
}

func (m *memRepo) RegisterVisitWithQueue(_ context.Context, v *medical.Visit) (*medical.Queue, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	q := &medical.Queue{ID: uuid.New(), VisitID: v.ID, QueueNumber: 1, QueueCode: "A-001", Status: "WAITING"}
	copyV := *v
	copyV.Queue = q
	m.visits[v.ID.String()] = copyV
	return q, nil
}

func (m *memRepo) FindVisitByID(_ context.Context, tenantID, visitID string) (*medical.Visit, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	v, ok := m.visits[visitID]
	if !ok || v.TenantID.String() != tenantID {
		return nil, medical.ErrNotFound
	}
	copyV := v
	return &copyV, nil
}

func (m *memRepo) FindVisitDetail(ctx context.Context, tenantID, visitID string) (*medical.Visit, error) {
	return m.FindVisitByID(ctx, tenantID, visitID)
}

func (m *memRepo) ListVisitsForReport(_ context.Context, tenantID string, _ medical.VisitReportFilter) ([]medical.Visit, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]medical.Visit, 0)
	for _, v := range m.visits {
		if v.TenantID.String() == tenantID {
			out = append(out, v)
		}
	}
	return out, nil
}

func (m *memRepo) RecordVitalSign(_ context.Context, visit *medical.Visit, vs *medical.VitalSign) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	v := m.visits[visit.ID.String()]
	v.VitalSign = vs
	v.Status = medical.VisitStatusTTVDone
	m.visits[visit.ID.String()] = v
	return nil
}

func (m *memRepo) CreateDiagnosis(_ context.Context, visit *medical.Visit, d *medical.Diagnosis) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	v := m.visits[visit.ID.String()]
	v.Diagnosis = d
	v.Status = medical.VisitStatusExamined
	m.visits[visit.ID.String()] = v
	return nil
}

func (m *memRepo) CreatePrescription(_ context.Context, p *medical.Prescription) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	v := m.visits[p.VisitID.String()]
	v.Prescription = p
	m.visits[p.VisitID.String()] = v
	return nil
}

func (m *memRepo) DispensePrescription(_ context.Context, visit *medical.Visit) (*medical.Prescription, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v := m.visits[visit.ID.String()]
	if v.Prescription == nil {
		return nil, medical.ErrNotFound
	}
	v.Prescription.Status = "DISPENSED"
	v.Status = medical.VisitStatusCompleted
	m.visits[visit.ID.String()] = v
	return v.Prescription, nil
}

type stubMasterClient struct{ err error }

func (s *stubMasterClient) ValidateVisitRefs(_ context.Context, _, _, _, _, _ string) error {
	return s.err
}

type mockAuthClient struct{ tenantID string }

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

func performReq(router *gin.Engine, method, target string, body []byte, token, tenantID string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, bytes.NewReader(body))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if tenantID != "" {
		req.Header.Set(middleware.TenantIDHeader, tenantID)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestMedicalServiceRBACAndWorkflow(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tenantA := "11111111-1111-1111-1111-111111111101"
	tenantB := "11111111-1111-1111-1111-111111111102"
	authClient := &mockAuthClient{tenantID: tenantA}

	svc := medical.NewService(newMemRepo(), &stubMasterClient{})
	router := NewRouter(medical.NewHandler(svc), authClient, zap.NewNop())

	rec := performReq(router, http.MethodGet, "/api/v1/health", nil, "", "")
	assert.Equal(t, http.StatusOK, rec.Code)

	visitBody := `{"patient_id":"55555555-5555-5555-5555-555555555501","clinic_id":"33333333-3333-3333-3333-333333333301","doctor_id":"44444444-4444-4444-4444-444444444401","visit_date":"2026-12-17"}`

	// Unauthenticated -> 401
	rec = performReq(router, http.MethodPost, "/api/v1/visits", []byte(visitBody), "", tenantA)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)

	// NURSE cannot register visit -> 403
	rec = performReq(router, http.MethodPost, "/api/v1/visits", []byte(visitBody), "token-nurse", tenantA)
	assert.Equal(t, http.StatusForbidden, rec.Code)

	// REGISTRATION registers visit -> 201
	rec = performReq(router, http.MethodPost, "/api/v1/visits", []byte(visitBody), "token-reg", tenantA)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	var resp response.APIResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	visitID := resp.Data.(map[string]interface{})["id"].(string)

	// Cross-tenant GET -> 403
	rec = performReq(router, http.MethodGet, "/api/v1/visits/"+visitID, nil, "token-doctor", tenantB)
	assert.Equal(t, http.StatusForbidden, rec.Code)

	// DOCTOR cannot record TTV -> 403
	ttvBody := `{"chief_complaint":"Demam","systolic_bp":120,"diastolic_bp":80,"temperature_c":38.0,"weight_kg":60,"height_cm":170}`
	rec = performReq(router, http.MethodPost, "/api/v1/visits/"+visitID+"/vital-signs", []byte(ttvBody), "token-doctor", tenantA)
	assert.Equal(t, http.StatusForbidden, rec.Code)

	// NURSE records TTV -> 201
	rec = performReq(router, http.MethodPost, "/api/v1/visits/"+visitID+"/vital-signs", []byte(ttvBody), "token-nurse", tenantA)
	assert.Equal(t, http.StatusCreated, rec.Code)

	// NURSE cannot create diagnosis -> 403
	diagBody := `{"doctor_id":"44444444-4444-4444-4444-444444444401","anamnesis":"Batuk","icd10_code":"J00","diagnosis_notes":"ISPA"}`
	rec = performReq(router, http.MethodPost, "/api/v1/visits/"+visitID+"/diagnoses", []byte(diagBody), "token-nurse", tenantA)
	assert.Equal(t, http.StatusForbidden, rec.Code)

	// DOCTOR creates diagnosis -> 201
	rec = performReq(router, http.MethodPost, "/api/v1/visits/"+visitID+"/diagnoses", []byte(diagBody), "token-doctor", tenantA)
	assert.Equal(t, http.StatusCreated, rec.Code)

	// DOCTOR creates prescription -> 201
	prescBody := `{"doctor_id":"44444444-4444-4444-4444-444444444401","items":[{"medicine_name":"Paracetamol","dosage":"500mg","frequency":"3x1","quantity":10}]}`
	rec = performReq(router, http.MethodPost, "/api/v1/visits/"+visitID+"/prescriptions", []byte(prescBody), "token-doctor", tenantA)
	assert.Equal(t, http.StatusCreated, rec.Code)

	// DOCTOR cannot dispense prescription -> 403
	rec = performReq(router, http.MethodPost, "/api/v1/visits/"+visitID+"/prescriptions/dispense", nil, "token-doctor", tenantA)
	assert.Equal(t, http.StatusForbidden, rec.Code)

	// PHARMACIST dispenses prescription -> 200
	rec = performReq(router, http.MethodPost, "/api/v1/visits/"+visitID+"/prescriptions/dispense", nil, "token-pharm", tenantA)
	assert.Equal(t, http.StatusOK, rec.Code)

	// Cross-clinic doctor rejected by master-srv gRPC -> 400
	badSvc := medical.NewService(newMemRepo(), &stubMasterClient{err: errors.Join(medical.ErrValidation, errors.New("dokter tidak terdaftar pada poli yang dipilih"))})
	badRouter := NewRouter(medical.NewHandler(badSvc), authClient, zap.NewNop())
	rec = performReq(badRouter, http.MethodPost, "/api/v1/visits", []byte(visitBody), "token-reg", tenantA)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
}
