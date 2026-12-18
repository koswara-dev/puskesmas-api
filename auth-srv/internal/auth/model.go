package auth

import (
	"time"

	"github.com/google/uuid"
)

// User represents a Puskesmas staff account in the users table.
type User struct {
	ID           uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	TenantID     uuid.UUID `gorm:"type:uuid;index;not null"`
	Username     string    `gorm:"type:varchar(50);uniqueIndex;not null"`
	Email        string    `gorm:"type:varchar(120);uniqueIndex;not null"`
	PasswordHash string    `gorm:"type:text;not null"`
	Role         string    `gorm:"type:varchar(30);not null"`
	IsActive     bool      `gorm:"not null;default:true"`
	PhotoKey     string    `gorm:"type:text"`
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// PhotoResponse returns the MinIO object key and a short-lived presigned URL.
type PhotoResponse struct {
	PhotoKey string `json:"photo_key"`
	PhotoURL string `json:"photo_url"`
}

// LoginRequest carries credentials for POST /api/v1/auth/login.
type LoginRequest struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

// LoginResponse returns the signed JWT and non-sensitive user metadata.
type LoginResponse struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int64  `json:"expires_in"`
	UserID      string `json:"user_id"`
	Role        string `json:"role"`
	TenantID    string `json:"tenant_id"`
}
