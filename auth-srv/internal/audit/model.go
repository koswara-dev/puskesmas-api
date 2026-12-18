package audit

import (
	"time"

	"github.com/google/uuid"
)

// AuditLog represents an append-only compliance audit trail entry.
type AuditLog struct {
	ID            uuid.UUID  `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	TenantID      uuid.UUID  `gorm:"type:uuid;index;not null" json:"tenant_id"`
	CorrelationID string     `gorm:"type:varchar(64);index;not null" json:"correlation_id"`
	ActorID       *uuid.UUID `gorm:"type:uuid;index" json:"actor_id,omitempty"`
	ActorRole     string     `gorm:"type:varchar(30)" json:"actor_role,omitempty"`
	Action        string     `gorm:"type:varchar(50);not null" json:"action"`
	EntityType    string     `gorm:"type:varchar(50);not null" json:"entity_type"`
	EntityID      string     `gorm:"type:varchar(64)" json:"entity_id,omitempty"`
	IPAddress     string     `gorm:"type:varchar(45)" json:"ip_address,omitempty"`
	Metadata      string     `gorm:"type:jsonb;default:'{}'" json:"metadata,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
}
