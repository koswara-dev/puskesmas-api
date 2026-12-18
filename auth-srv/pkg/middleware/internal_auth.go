package middleware

import (
	"crypto/subtle"
	"net/http"

	"github.com/gin-gonic/gin"
	"auth-srv/pkg/response"
)

// InternalServiceKeyHeader is the header carrying the shared secret for internal service-to-service calls.
const InternalServiceKeyHeader = "X-Internal-Service-Key"

// InternalServiceAuth protects /internal/* endpoints from unauthorized public access.
func InternalServiceAuth(expectedKey string) gin.HandlerFunc {
	return func(c *gin.Context) {
		provided := c.GetHeader(InternalServiceKeyHeader)
		if expectedKey == "" || subtle.ConstantTimeCompare([]byte(provided), []byte(expectedKey)) != 1 {
			response.JSONError(c, http.StatusUnauthorized, "akses internal service ditolak", nil)
			c.Abort()
			return
		}
		c.Next()
	}
}
