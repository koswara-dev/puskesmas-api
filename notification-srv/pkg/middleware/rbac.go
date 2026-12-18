package middleware

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"notification-srv/pb/authpb"
)

const (
	UserIDContextKey   = "user_id"
	UserRoleContextKey = "user_role"
)

// TokenInfo holds validated identity claims returned by auth-srv via gRPC.
type TokenInfo struct {
	UserID   string
	Role     string
	TenantID string
}

// AuthClient validates Bearer tokens via gRPC against auth-srv.
type AuthClient interface {
	ValidateToken(ctx context.Context, corrID, token, tenantID string) (*TokenInfo, error)
}

// GRPCAuthClient implements AuthClient using authpb.AuthServiceClient.
type GRPCAuthClient struct {
	client     authpb.AuthServiceClient
	serviceKey string
}

// NewGRPCAuthClient creates a gRPC AuthClient.
func NewGRPCAuthClient(client authpb.AuthServiceClient, serviceKey string) *GRPCAuthClient {
	return &GRPCAuthClient{client: client, serviceKey: serviceKey}
}

func (g *GRPCAuthClient) ValidateToken(ctx context.Context, corrID, token, tenantID string) (*TokenInfo, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	md := metadata.Pairs(
		"x-internal-service-key", g.serviceKey,
		"x-correlation-id", corrID,
		"x-tenant-id", tenantID,
	)
	ctx = metadata.NewOutgoingContext(ctx, md)

	resp, err := g.client.ValidateToken(ctx, &authpb.ValidateTokenRequest{
		Token:    token,
		TenantId: tenantID,
	})
	if err != nil {
		return nil, err
	}
	return &TokenInfo{
		UserID:   resp.GetUserId(),
		Role:     resp.GetRole(),
		TenantID: resp.GetTenantId(),
	}, nil
}

// AuthGRPCMiddleware validates Bearer JWT via gRPC to auth-srv and enforces tenant isolation.
func AuthGRPCMiddleware(authClient AuthClient) gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := strings.TrimSpace(c.GetHeader("Authorization"))
		if !strings.HasPrefix(authHeader, "Bearer ") {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"success": false,
				"message": "autentikasi diperlukan",
			})
			return
		}

		token := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
		requestedTenant := strings.TrimSpace(c.GetHeader(TenantIDHeader))

		info, err := authClient.ValidateToken(
			c.Request.Context(),
			c.GetString(CorrelationIDContextKey),
			token,
			requestedTenant,
		)
		if err != nil {
			st, ok := status.FromError(err)
			if ok && st.Code() == codes.PermissionDenied {
				c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
					"success": false,
					"message": st.Message(),
				})
				return
			}
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"success": false,
				"message": "token tidak valid atau sudah kedaluwarsa",
			})
			return
		}

		c.Set(UserIDContextKey, info.UserID)
		c.Set(UserRoleContextKey, info.Role)
		c.Set(TenantIDContextKey, info.TenantID)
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
