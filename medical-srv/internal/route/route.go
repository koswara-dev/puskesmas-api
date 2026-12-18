package route

import (
	"os"

	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
	"go.uber.org/zap"
	_ "medical-srv/docs"
	"medical-srv/internal/medical"
	"medical-srv/pkg/middleware"
	"medical-srv/pkg/response"
)

// NewRouter configures the Gin engine, Zap logger, Swagger UI, gRPC JWT Auth, and RBAC routes for medical-srv.
func NewRouter(medicalHandler *medical.Handler, authClient middleware.AuthClient, log *zap.Logger) *gin.Engine {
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
				"service": "medical-srv",
				"status":  "UP",
			}, nil)
		})

		visits := v1.Group("/visits")
		visits.Use(middleware.AuthGRPCMiddleware(authClient))
		{
			visits.POST("", middleware.RequireRoles("ADMIN", "REGISTRATION"), medicalHandler.RegisterVisit)
			visits.GET("/report/pdf", middleware.RequireRoles("ADMIN", "REGISTRATION", "NURSE", "DOCTOR", "PHARMACIST"), medicalHandler.ExportVisitSummaryPDF)
			visits.GET("/:id", middleware.RequireRoles("ADMIN", "REGISTRATION", "NURSE", "DOCTOR", "PHARMACIST"), medicalHandler.GetVisitDetail)
			visits.GET("/:id/report/pdf", middleware.RequireRoles("ADMIN", "REGISTRATION", "NURSE", "DOCTOR", "PHARMACIST"), medicalHandler.ExportVisitDetailPDF)
			visits.POST("/:id/vital-signs", middleware.RequireRoles("NURSE"), medicalHandler.RecordVitalSign)
			visits.POST("/:id/diagnoses", middleware.RequireRoles("DOCTOR"), medicalHandler.CreateDiagnosis)
			visits.POST("/:id/prescriptions", middleware.RequireRoles("DOCTOR"), medicalHandler.CreatePrescription)
			visits.POST("/:id/prescriptions/dispense", middleware.RequireRoles("PHARMACIST"), medicalHandler.DispensePrescription)
		}
	}

	return r
}
