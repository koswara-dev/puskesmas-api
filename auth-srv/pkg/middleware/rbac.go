package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const (
	UserIDContextKey   = "user_id"
	UserRoleContextKey = "user_role"
)

// JWTClaims defines the signed token payload for puskesmas-api.
type JWTClaims struct {
	UserID   string `json:"user_id"`
	Role     string `json:"role"`
	TenantID string `json:"tenant_id"`
	jwt.RegisteredClaims
}

// JWTAuth validates the Bearer JWT and enforces tenant_id isolation against X-Tenant-ID.
func JWTAuth(jwtSecret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := strings.TrimSpace(c.GetHeader("Authorization"))
		if !strings.HasPrefix(authHeader, "Bearer ") {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"success": false,
				"message": "autentikasi diperlukan",
			})
			return
		}

		tokenStr := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
		claims := &JWTClaims{}
		token, err := jwt.ParseWithClaims(tokenStr, claims, func(t *jwt.Token) (interface{}, error) {
			if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, jwt.ErrSignatureInvalid
			}
			return []byte(jwtSecret), nil
		})
		if err != nil || !token.Valid {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"success": false,
				"message": "token tidak valid atau sudah kedaluwarsa",
			})
			return
		}

		headerTenant := strings.TrimSpace(c.GetHeader(TenantIDHeader))
		if headerTenant == "" {
			if _, err := uuid.Parse(claims.TenantID); err != nil {
				c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
					"success": false,
					"message": "klaim tenant tidak valid",
				})
				return
			}
			headerTenant = claims.TenantID
		} else if headerTenant != claims.TenantID {
			// Mitigasi OWASP API1:2023 BOLA lintas Puskesmas
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"success": false,
				"message": "akses ditolak: tenant tidak sesuai dengan token",
			})
			return
		}

		c.Set(UserIDContextKey, claims.UserID)
		c.Set(UserRoleContextKey, claims.Role)
		c.Set(TenantIDContextKey, headerTenant)
		c.Next()
	}
}

// RequireRoles restricts endpoint access to the allowed RBAC roles (OWASP API5:2023 BFLA).
func RequireRoles(allowedRoles ...string) gin.HandlerFunc {
	roleSet := make(map[string]struct{}, len(allowedRoles))
	for _, r := range allowedRoles {
		roleSet[r] = struct{}{}
	}

	return func(c *gin.Context) {
		roleVal, exists := c.Get(UserRoleContextKey)
		if !exists {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"success": false,
				"message": "autentikasi diperlukan",
			})
			return
		}

		role, ok := roleVal.(string)
		if !ok {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"success": false,
				"message": "akses ditolak",
			})
			return
		}

		if _, permitted := roleSet[role]; !permitted {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"success": false,
				"message": "role anda tidak memiliki izin untuk aksi ini",
			})
			return
		}
		c.Next()
	}
}
