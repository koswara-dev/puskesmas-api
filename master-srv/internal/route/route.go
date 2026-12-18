package route

import (
	"os"

	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
	"go.uber.org/zap"
	_ "master-srv/docs"
	"master-srv/internal/master"
	"master-srv/pkg/middleware"
	"master-srv/pkg/response"
)

// NewRouter configures the Gin engine, Zap logger, Swagger UI, gRPC JWT Auth, and RBAC routes for master-srv.
func NewRouter(masterHandler *master.Handler, authClient middleware.AuthClient, log *zap.Logger) *gin.Engine {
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
				"service": "master-srv",
				"status":  "UP",
			}, nil)
		})

		secured := v1.Group("")
		secured.Use(middleware.AuthGRPCMiddleware(authClient))
		registerMasterRoutes(secured, masterHandler)
	}

	return r
}
