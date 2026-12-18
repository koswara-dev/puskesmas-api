package auth

import (
	"context"
	"errors"

	"gorm.io/gorm"
)

// ErrInvalidCredentials is returned for any login failure without leaking whether the username exists.
var ErrInvalidCredentials = errors.New("username atau password salah")

// ErrUserNotFound is returned when a user record does not exist in the tenant.
var ErrUserNotFound = errors.New("user tidak ditemukan")

// UserRepository defines user lookup and profile photo persistence operations.
type UserRepository interface {
	FindByUsername(ctx context.Context, username string) (*User, error)
	FindByID(ctx context.Context, tenantID, userID string) (*User, error)
	UpdatePhotoKey(ctx context.Context, tenantID, userID, photoKey string) error
}

type gormUserRepo struct {
	db *gorm.DB
}

// NewUserRepository creates a GORM-backed UserRepository.
func NewUserRepository(db *gorm.DB) UserRepository {
	return &gormUserRepo{db: db}
}

func (r *gormUserRepo) FindByUsername(ctx context.Context, username string) (*User, error) {
	var u User
	err := r.db.WithContext(ctx).First(&u, "username = ?", username).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrInvalidCredentials
	}
	return &u, err
}

func (r *gormUserRepo) FindByID(ctx context.Context, tenantID, userID string) (*User, error) {
	var u User
	err := r.db.WithContext(ctx).First(&u, "tenant_id = ? AND id = ?", tenantID, userID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrUserNotFound
	}
	return &u, err
}

func (r *gormUserRepo) UpdatePhotoKey(ctx context.Context, tenantID, userID, photoKey string) error {
	return r.db.WithContext(ctx).Model(&User{}).
		Where("tenant_id = ? AND id = ?", tenantID, userID).
		Update("photo_key", photoKey).Error
}
