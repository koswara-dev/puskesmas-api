package auth

import (
	"bytes"
	"context"
	"io"
	"testing"
	"time"

	"auth-srv/internal/audit"
	"auth-srv/pb/authpb"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// unit testing
type mockUserRepo struct {
	users map[string]User
}

func (m *mockUserRepo) FindByUsername(_ context.Context, username string) (*User, error) {
	u, ok := m.users[username]
	if !ok {
		return nil, ErrInvalidCredentials
	}
	copyU := u
	return &copyU, nil
}

func (m *mockUserRepo) FindByID(_ context.Context, tenantID, userID string) (*User, error) {
	for _, u := range m.users {
		if u.TenantID.String() == tenantID && u.ID.String() == userID {
			copyU := u
			return &copyU, nil
		}
	}
	return nil, ErrUserNotFound
}

func (m *mockUserRepo) UpdatePhotoKey(_ context.Context, tenantID, userID, photoKey string) error {
	for k, u := range m.users {
		if u.TenantID.String() == tenantID && u.ID.String() == userID {
			u.PhotoKey = photoKey
			m.users[k] = u
			return nil
		}
	}
	return ErrUserNotFound
}

type mockObjectStorage struct {
	objects map[string][]byte
}

func (s *mockObjectStorage) Upload(_ context.Context, key string, r io.Reader, _ int64, _ string) error {
	b, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	s.objects[key] = b
	return nil
}

func (s *mockObjectStorage) PresignedGetURL(_ context.Context, key string, _ time.Duration) (string, error) {
	return "http://localhost:9000/puskesmas-users/" + key + "?sig=test", nil
}

type mockAuditRepo struct {
	entries []audit.AuditLog
}

func (m *mockAuditRepo) Append(_ context.Context, entry *audit.AuditLog) error {
	m.entries = append(m.entries, *entry)
	return nil
}

func (m *mockAuditRepo) List(_ context.Context, tenantID string, _, _ int) ([]audit.AuditLog, int64, error) {
	var out []audit.AuditLog
	for _, e := range m.entries {
		if e.TenantID.String() == tenantID {
			out = append(out, e)
		}
	}
	return out, int64(len(out)), nil
}

func TestLoginAndGRPCValidateToken(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("Password123!"), bcrypt.MinCost)
	require.NoError(t, err)

	tenantA := uuid.MustParse("11111111-1111-1111-1111-111111111101")
	tenantB := uuid.MustParse("11111111-1111-1111-1111-111111111102")

	uRepo := &mockUserRepo{
		users: map[string]User{
			"admin_bgr": {
				ID:           uuid.New(),
				TenantID:     tenantA,
				Username:     "admin_bgr",
				PasswordHash: string(hash),
				Role:         "ADMIN",
				IsActive:     true,
			},
			"inactive_user": {
				ID:           uuid.New(),
				TenantID:     tenantA,
				Username:     "inactive_user",
				PasswordHash: string(hash),
				Role:         "DOCTOR",
				IsActive:     false,
			},
		},
	}
	aRepo := &mockAuditRepo{}
	svc := NewService(uRepo, aRepo, "test-jwt-secret-key-min-32-characters", time.Hour)

	tests := []struct {
		name     string
		username string
		password string
		wantErr  bool
	}{
		{name: "positive_valid_login", username: "admin_bgr", password: "Password123!", wantErr: false},
		{name: "negative_wrong_password", username: "admin_bgr", password: "WrongPassword", wantErr: true},
		{name: "negative_unknown_user", username: "unknown", password: "Password123!", wantErr: true},
		{name: "negative_inactive_user", username: "inactive_user", password: "Password123!", wantErr: true},
	}

	var validToken string
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res, err := svc.Login(context.Background(), "corr-1", "127.0.0.1", LoginRequest{
				Username: tc.username,
				Password: tc.password,
			})
			if tc.wantErr {
				assert.ErrorIs(t, err, ErrInvalidCredentials)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, "ADMIN", res.Role)
			assert.Equal(t, tenantA.String(), res.TenantID)
			validToken = res.AccessToken
		})
	}

	assert.Len(t, aRepo.entries, 1)
	assert.Equal(t, "LOGIN", aRepo.entries[0].Action)

	grpcSrv := NewGRPCServer(svc, aRepo)

	// Same tenant -> OK
	vResp, err := grpcSrv.ValidateToken(context.Background(), &authpb.ValidateTokenRequest{
		Token:    validToken,
		TenantId: tenantA.String(),
	})
	require.NoError(t, err)
	assert.True(t, vResp.GetValid())
	assert.Equal(t, "ADMIN", vResp.GetRole())

	// Cross-tenant -> PermissionDenied
	_, err = grpcSrv.ValidateToken(context.Background(), &authpb.ValidateTokenRequest{
		Token:    validToken,
		TenantId: tenantB.String(),
	})
	assert.Equal(t, codes.PermissionDenied, status.Code(err))

	// Invalid token -> Unauthenticated
	_, err = grpcSrv.ValidateToken(context.Background(), &authpb.ValidateTokenRequest{
		Token: "bad.token.value",
	})
	assert.Equal(t, codes.Unauthenticated, status.Code(err))
}

func TestUploadAndGetMyPhoto(t *testing.T) {
	tenantA := uuid.MustParse("11111111-1111-1111-1111-111111111101")
	userID := uuid.New()

	uRepo := &mockUserRepo{
		users: map[string]User{
			"admin_bgr": {ID: userID, TenantID: tenantA, Username: "admin_bgr", Role: "ADMIN", IsActive: true},
		},
	}
	aRepo := &mockAuditRepo{}
	st := &mockObjectStorage{objects: make(map[string][]byte)}
	svc := NewService(uRepo, aRepo, "test-jwt-secret-key-min-32-characters", time.Hour, st)

	// Minimal valid JPEG header bytes
	jpegBytes := append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, bytes.Repeat([]byte("a"), 100)...)

	res, err := svc.UploadMyPhoto(context.Background(), tenantA.String(), userID.String(), "ADMIN", "corr-1", "127.0.0.1", jpegBytes)
	require.NoError(t, err)
	assert.Contains(t, res.PhotoKey, tenantA.String()+"/users/"+userID.String()+"/profile.jpg")
	assert.Contains(t, res.PhotoURL, "http://localhost:9000/puskesmas-users/")
	assert.Len(t, aRepo.entries, 1)
	assert.Equal(t, "UPLOAD_USER_PHOTO", aRepo.entries[0].Action)

	got, err := svc.GetMyPhoto(context.Background(), tenantA.String(), userID.String())
	require.NoError(t, err)
	assert.Equal(t, res.PhotoKey, got.PhotoKey)

	// Negative: invalid MIME (plain text)
	_, err = svc.UploadMyPhoto(context.Background(), tenantA.String(), userID.String(), "ADMIN", "corr-2", "127.0.0.1", []byte("hello plain text"))
	assert.ErrorIs(t, err, ErrPhotoValidation)

	// Negative: oversized (> 2 MB)
	oversized := bytes.Repeat([]byte{0xFF}, MaxPhotoSizeBytes+10)
	_, err = svc.UploadMyPhoto(context.Background(), tenantA.String(), userID.String(), "ADMIN", "corr-3", "127.0.0.1", oversized)
	assert.ErrorIs(t, err, ErrPhotoValidation)
}
