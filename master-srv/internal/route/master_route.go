package route

import (
	"master-srv/internal/master"
	"master-srv/pkg/middleware"

	"github.com/gin-gonic/gin"
)

func registerMasterRoutes(rg *gin.RouterGroup, h *master.Handler) {
	patients := rg.Group("/patients")
	{
		patients.POST("", middleware.RequireRoles("ADMIN", "REGISTRATION"), h.CreatePatient)
		patients.POST("/import", middleware.RequireRoles("ADMIN", "REGISTRATION"), h.ImportPatients)
		patients.GET("/import/:job_id", middleware.RequireRoles("ADMIN", "REGISTRATION"), h.GetImportStatus)
		patients.POST("/search", middleware.RequireRoles("ADMIN", "REGISTRATION"), h.SearchPatientByNIK)
		patients.POST("/validate-bpjs", middleware.RequireRoles("ADMIN", "REGISTRATION"), h.ValidateBPJS)
		patients.PUT("/:id", middleware.RequireRoles("ADMIN", "REGISTRATION"), h.UpdatePatient)
		patients.GET("", middleware.RequireRoles("ADMIN", "REGISTRATION", "NURSE", "DOCTOR"), h.ListPatients)
		patients.GET("/:id", middleware.RequireRoles("ADMIN", "REGISTRATION", "NURSE", "DOCTOR"), h.GetPatientByID)
	}

	clinics := rg.Group("/clinics")
	clinics.Use(middleware.RequireRoles("ADMIN"))
	{
		clinics.POST("", h.CreateClinic)
		clinics.GET("", h.ListClinics)
	}

	doctors := rg.Group("/doctors")
	doctors.Use(middleware.RequireRoles("ADMIN"))
	{
		doctors.POST("", h.CreateDoctor)
		doctors.GET("", h.ListDoctors)
	}
}
