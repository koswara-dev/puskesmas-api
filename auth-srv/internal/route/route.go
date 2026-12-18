package route

import (
	"os"

	_ "auth-srv/docs"
	"auth-srv/internal/audit"
	"auth-srv/internal/auth"
	"auth-srv/pkg/middleware"
	"auth-srv/pkg/response"
	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
	"go.uber.org/zap"
)

// NewRouter configures HTTP routes for auth-srv (login, user photo, Swagger UI, and ADMIN-only audit logs).
func NewRouter(authHandler *auth.Handler, auditHandler *audit.Handler, jwtSecret string, log *zap.Logger) *gin.Engine {
	if os.Getenv("APP_ENV") == "production" {
		gin.SetMode(gin.ReleaseMode)
	}

	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(middleware.CorrelationID())
	r.Use(middleware.ZapLogger(log))

	r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))

	v1 := r.Group("/api/v1")
	{
		v1.GET("/health", func(c *gin.Context) {
			response.OK(c, "service healthy", gin.H{
				"service": "auth-srv",
				"status":  "UP",
			}, nil)
		})

		v1.POST("/auth/login", authHandler.Login)

		profileGroup := v1.Group("/auth/me")
		profileGroup.Use(middleware.JWTAuth(jwtSecret))
		{
			profileGroup.POST("/photo", authHandler.UploadMyPhoto)
			profileGroup.GET("/photo", authHandler.GetMyPhoto)
		}

		auditGroup := v1.Group("/audit-logs")
		auditGroup.Use(middleware.JWTAuth(jwtSecret))
		auditGroup.Use(middleware.RequireRoles("ADMIN"))
		{
			auditGroup.GET("", auditHandler.List)
		}
	}

	return r
}
