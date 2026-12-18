package route

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"auth-srv/internal/audit"
	"auth-srv/internal/auth"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
)

type stubUserRepo struct {
	users map[string]auth.User
}

func (s *stubUserRepo) FindByUsername(_ context.Context, username string) (*auth.User, error) {
	u, ok := s.users[username]
	if !ok {
		return nil, auth.ErrInvalidCredentials
	}
	copyU := u
	return &copyU, nil
}

func (s *stubUserRepo) FindByID(_ context.Context, _, _ string) (*auth.User, error) {
	return nil, auth.ErrUserNotFound
}

func (s *stubUserRepo) UpdatePhotoKey(_ context.Context, _, _, _ string) error {
	return nil
}

type stubAuditRepo struct{}

func (s *stubAuditRepo) Append(_ context.Context, _ *audit.AuditLog) error { return nil }
func (s *stubAuditRepo) List(_ context.Context, _ string, _, _ int) ([]audit.AuditLog, int64, error) {
	return []audit.AuditLog{}, 0, nil
}

func TestAuditLogsRBACMatrix(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("Password123!"), bcrypt.MinCost)
	require.NoError(t, err)

	tenantA := uuid.MustParse("11111111-1111-1111-1111-111111111101")
	tenantB := uuid.MustParse("11111111-1111-1111-1111-111111111102")
	secret := "test-jwt-secret-key-min-32-characters"

	uRepo := &stubUserRepo{
		users: map[string]auth.User{
			"admin_bgr": {ID: uuid.New(), TenantID: tenantA, Username: "admin_bgr", PasswordHash: string(hash), Role: "ADMIN", IsActive: true},
			"doc_bgr":   {ID: uuid.New(), TenantID: tenantA, Username: "doc_bgr", PasswordHash: string(hash), Role: "DOCTOR", IsActive: true},
		},
	}
	aRepo := &stubAuditRepo{}
	svc := auth.NewService(uRepo, aRepo, secret, time.Hour)
	router := NewRouter(auth.NewHandler(svc), audit.NewHandler(aRepo), secret, zap.NewNop())

	adminLogin, err := svc.Login(context.Background(), "c1", "127.0.0.1", auth.LoginRequest{Username: "admin_bgr", Password: "Password123!"})
	require.NoError(t, err)
	docLogin, err := svc.Login(context.Background(), "c2", "127.0.0.1", auth.LoginRequest{Username: "doc_bgr", Password: "Password123!"})
	require.NoError(t, err)

	tests := []struct {
		name     string
		token    string
		tenantID string
		wantCode int
	}{
		{name: "positive_admin_same_tenant", token: adminLogin.AccessToken, tenantID: tenantA.String(), wantCode: http.StatusOK},
		{name: "negative_no_token", token: "", tenantID: tenantA.String(), wantCode: http.StatusUnauthorized},
		{name: "negative_doctor_forbidden", token: docLogin.AccessToken, tenantID: tenantA.String(), wantCode: http.StatusForbidden},
		{name: "negative_admin_cross_tenant", token: adminLogin.AccessToken, tenantID: tenantB.String(), wantCode: http.StatusForbidden},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/v1/audit-logs", nil)
			if tc.token != "" {
				req.Header.Set("Authorization", "Bearer "+tc.token)
			}
			if tc.tenantID != "" {
				req.Header.Set("X-Tenant-ID", tc.tenantID)
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			assert.Equal(t, tc.wantCode, rec.Code)
		})
	}
}
