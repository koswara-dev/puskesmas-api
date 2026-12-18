package route

import (
	"os"

	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
	"go.uber.org/zap"
	_ "notification-srv/docs"
	"notification-srv/internal/notification"
	"notification-srv/pkg/middleware"
	"notification-srv/pkg/response"
)

// NewRouter configures HTTP routes, Swagger UI, JWT gRPC auth, and RBAC for notification-srv.
func NewRouter(h *notification.Handler, authClient middleware.AuthClient, log *zap.Logger) *gin.Engine {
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
				"service": "notification-srv",
				"status":  "UP",
			}, nil)
		})

		notif := v1.Group("/notifications")
		notif.Use(middleware.AuthGRPCMiddleware(authClient))
		{
			notif.GET("/stream", middleware.RequireRoles("ADMIN", "REGISTRATION", "NURSE", "DOCTOR", "PHARMACIST"), h.Stream)
			notif.POST("/publish", middleware.RequireRoles("ADMIN"), h.Publish)
		}
	}

	return r
}
