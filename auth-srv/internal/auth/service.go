package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"auth-srv/internal/audit"
	"auth-srv/internal/storage"
	"auth-srv/pkg/middleware"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

const MaxPhotoSizeBytes = 2 << 20 // 2 MB

var (
	ErrPhotoValidation = errors.New("validasi file foto gagal")
	ErrPhotoNotFound   = errors.New("foto profil belum tersedia")
)

// Service handles user authentication, JWT issuance/validation, profile photos, and audit logging.
type Service struct {
	users     UserRepository
	audits    audit.Repository
	storage   storage.ObjectStorage
	jwtSecret string
	tokenTTL  time.Duration
}

// NewService creates a new auth Service.
func NewService(users UserRepository, audits audit.Repository, jwtSecret string, tokenTTL time.Duration, storages ...storage.ObjectStorage) *Service {
	var st storage.ObjectStorage
	if len(storages) > 0 {
		st = storages[0]
	}
	return &Service{
		users:     users,
		audits:    audits,
		storage:   st,
		jwtSecret: jwtSecret,
		tokenTTL:  tokenTTL,
	}
}

// Login verifies username/password via bcrypt, signs a JWT with tenant_id & role, and records an audit log.
func (s *Service) Login(ctx context.Context, corrID, ip string, req LoginRequest) (*LoginResponse, error) {
	username := strings.TrimSpace(req.Username)
	user, err := s.users.FindByUsername(ctx, username)
	if err != nil || !user.IsActive {
		return nil, ErrInvalidCredentials
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		return nil, ErrInvalidCredentials
	}

	now := time.Now()
	exp := now.Add(s.tokenTTL)
	claims := middleware.JWTClaims{
		UserID:   user.ID.String(),
		Role:     user.Role,
		TenantID: user.TenantID.String(),
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   user.ID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(exp),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString([]byte(s.jwtSecret))
	if err != nil {
		return nil, fmt.Errorf("gagal menandatangani token: %w", err)
	}

	if s.audits != nil {
		metaBytes, _ := json.Marshal(map[string]string{"username": user.Username})
		_ = s.audits.Append(ctx, &audit.AuditLog{
			ID:            uuid.New(),
			TenantID:      user.TenantID,
			CorrelationID: corrID,
			ActorID:       &user.ID,
			ActorRole:     user.Role,
			Action:        "LOGIN",
			EntityType:    "users",
			EntityID:      user.ID.String(),
			IPAddress:     ip,
			Metadata:      string(metaBytes),
			CreatedAt:     now,
		})
	}

	return &LoginResponse{
		AccessToken: signed,
		TokenType:   "Bearer",
		ExpiresIn:   int64(s.tokenTTL.Seconds()),
		UserID:      user.ID.String(),
		Role:        user.Role,
		TenantID:    user.TenantID.String(),
	}, nil
}

// ValidateToken verifies JWT signature/expiry and returns claims.
func (s *Service) ValidateToken(tokenStr string) (*middleware.JWTClaims, error) {
	claims := &middleware.JWTClaims{}
	token, err := jwt.ParseWithClaims(tokenStr, claims, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, jwt.ErrSignatureInvalid
		}
		return []byte(s.jwtSecret), nil
	})
	if err != nil || !token.Valid {
		return nil, fmt.Errorf("token tidak valid atau sudah kedaluwarsa")
	}
	return claims, nil
}

// UploadMyPhoto validates size/MIME type, uploads to MinIO under tenant/user path, updates users.photo_key, and logs audit.
func (s *Service) UploadMyPhoto(ctx context.Context, tenantID, userID, role, corrID, ip string, data []byte) (*PhotoResponse, error) {
	if s.storage == nil {
		return nil, fmt.Errorf("object storage belum dikonfigurasi")
	}
	if len(data) == 0 || len(data) > MaxPhotoSizeBytes {
		return nil, errors.Join(ErrPhotoValidation, errors.New("ukuran foto harus antara 1 byte hingga 2 MB"))
	}

	mimeType := http.DetectContentType(data)
	ext, ok := map[string]string{
		"image/jpeg": ".jpg",
		"image/png":  ".png",
		"image/webp": ".webp",
	}[mimeType]
	if !ok {
		return nil, errors.Join(ErrPhotoValidation, errors.New("format foto harus JPEG, PNG, atau WEBP"))
	}

	objectKey := fmt.Sprintf("tenants/%s/users/%s/profile%s", tenantID, userID, ext)
	if err := s.storage.Upload(ctx, objectKey, bytes.NewReader(data), int64(len(data)), mimeType); err != nil {
		return nil, err
	}
	if err := s.users.UpdatePhotoKey(ctx, tenantID, userID, objectKey); err != nil {
		return nil, err
	}

	if s.audits != nil {
		tUUID, _ := uuid.Parse(tenantID)
		uUUID, _ := uuid.Parse(userID)
		metaBytes, _ := json.Marshal(map[string]string{"photo_key": objectKey, "mime_type": mimeType})
		_ = s.audits.Append(ctx, &audit.AuditLog{
			ID:            uuid.New(),
			TenantID:      tUUID,
			CorrelationID: corrID,
			ActorID:       &uUUID,
			ActorRole:     role,
			Action:        "UPLOAD_USER_PHOTO",
			EntityType:    "users",
			EntityID:      userID,
			IPAddress:     ip,
			Metadata:      string(metaBytes),
			CreatedAt:     time.Now(),
		})
	}

	url, err := s.storage.PresignedGetURL(ctx, objectKey, 15*time.Minute)
	if err != nil {
		return nil, err
	}
	return &PhotoResponse{PhotoKey: objectKey, PhotoURL: url}, nil
}

// GetMyPhoto returns the user's photo_key and a fresh 15-minute presigned URL.
func (s *Service) GetMyPhoto(ctx context.Context, tenantID, userID string) (*PhotoResponse, error) {
	if s.storage == nil {
		return nil, fmt.Errorf("object storage belum dikonfigurasi")
	}
	user, err := s.users.FindByID(ctx, tenantID, userID)
	if err != nil {
		return nil, err
	}
	if user.PhotoKey == "" {
		return nil, ErrPhotoNotFound
	}
	url, err := s.storage.PresignedGetURL(ctx, user.PhotoKey, 15*time.Minute)
	if err != nil {
		return nil, err
	}
	return &PhotoResponse{PhotoKey: user.PhotoKey, PhotoURL: url}, nil
}
