package middleware

import (
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"notification-srv/pkg/response"
)

const (
	// TenantIDHeader is the HTTP header identifying the Puskesmas tenant.
	TenantIDHeader = "X-Tenant-ID"
	// TenantIDContextKey is the gin.Context key storing the validated tenant UUID.
	TenantIDContextKey = "tenant_id"
)

// TenantContext enforces a valid UUID X-Tenant-ID header on multi-tenant endpoints.
func TenantContext() gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID := strings.TrimSpace(c.GetHeader(TenantIDHeader))
		if tenantID == "" {
			response.BadRequest(c, "header X-Tenant-ID wajib diisi", map[string]string{
				"header": "X-Tenant-ID tidak boleh kosong",
			})
			c.Abort()
			return
		}

		if _, err := uuid.Parse(tenantID); err != nil {
			response.BadRequest(c, "format X-Tenant-ID tidak valid", map[string]string{
				"header": "X-Tenant-ID harus berupa UUID yang valid",
			})
			c.Abort()
			return
		}

		c.Set(TenantIDContextKey, tenantID)
		c.Next()
	}
}
