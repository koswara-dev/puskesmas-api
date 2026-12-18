package main

import (
	"fmt"
	"os"

	"medical-srv/internal/medical"
	"medical-srv/internal/route"
	"medical-srv/pb/authpb"
	"medical-srv/pb/masterpb"
	"medical-srv/pb/notificationpb"
	"medical-srv/pkg/database"
	"medical-srv/pkg/middleware"

	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// @title           Puskesmas Medical Service API
// @version         1.0
// @description     Alur Pelayanan Klinis (Kunjungan, Antrean, TTV, Diagnosis, Resep, Dispense) dengan RBAC dan gRPC.
// @BasePath        /api/v1
// @securityDefinitions.apikey BearerAuth
// @in              header
// @name            Authorization
// @description     Masukkan token dengan format: Bearer <access_token>
func main() {
	database.LoadEnv(".env", "../.env")

	log, err := zap.NewProduction()
	if err != nil {
		panic(err)
	}
	defer func() { _ = log.Sync() }()

	db, err := database.NewPostgresDB()
	if err != nil {
		log.Fatal("gagal terhubung ke PostgreSQL", zap.Error(err))
	}

	if os.Getenv("APP_ENV") != "production" && (os.Getenv("RUN_AUTO_MIGRATE") == "true" || !db.Migrator().HasTable(&medical.Visit{})) {
		if err := db.AutoMigrate(
			&medical.Visit{},
			&medical.Queue{},
			&medical.VitalSign{},
			&medical.Diagnosis{},
			&medical.Prescription{},
			&medical.PrescriptionItem{},
		); err != nil {
			log.Fatal("gagal migrasi tabel medical", zap.Error(err))
		}
	}

	authGRPCAddr := os.Getenv("AUTH_GRPC_ADDR")
	if authGRPCAddr == "" {
		authGRPCAddr = "localhost:9083"
	}
	masterGRPCAddr := os.Getenv("MASTER_GRPC_ADDR")
	if masterGRPCAddr == "" {
		masterGRPCAddr = "localhost:9081"
	}
	notifGRPCAddr := os.Getenv("NOTIFICATION_GRPC_ADDR")
	if notifGRPCAddr == "" {
		notifGRPCAddr = "localhost:9084"
	}
	internalKey := os.Getenv("INTERNAL_SERVICE_KEY")
	if internalKey == "" {
		internalKey = "puskesmas-internal-secret"
	}

	authConn, err := grpc.NewClient(authGRPCAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatal("gagal terhubung gRPC ke auth-srv", zap.Error(err))
	}
	defer func() { _ = authConn.Close() }()

	masterConn, err := grpc.NewClient(masterGRPCAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatal("gagal terhubung gRPC ke master-srv", zap.Error(err))
	}
	defer func() { _ = masterConn.Close() }()

	authPBClient := authpb.NewAuthServiceClient(authConn)
	authClient := middleware.NewGRPCAuthClient(authPBClient, internalKey)
	auditClient := medical.NewGRPCAuditClient(authPBClient, internalKey)

	masterClient := medical.NewGRPCMasterClient(masterpb.NewMasterServiceClient(masterConn), internalKey)

	notifConn, err := grpc.NewClient(notifGRPCAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Warn("gagal membuat koneksi gRPC ke notification-srv", zap.Error(err))
	}
	var notifyClient medical.NotificationClient
	if notifConn != nil {
		defer func() { _ = notifConn.Close() }()
		notifyClient = medical.NewGRPCNotificationClient(notificationpb.NewNotificationServiceClient(notifConn), internalKey)
	}

	repo := medical.NewRepository(db)
	svc := medical.NewService(repo, masterClient)
	handler := medical.NewHandler(svc, auditClient, notifyClient)

	router := route.NewRouter(handler, authClient, log)

	port := os.Getenv("MEDICAL_PORT")
	if port == "" {
		port = os.Getenv("PORT")
	}
	if port == "" {
		port = "8082"
	}

	log.Info("medical-srv HTTP listening", zap.String("port", port))
	if err := router.Run(fmt.Sprintf(":%s", port)); err != nil {
		log.Fatal("gagal menjalankan HTTP server", zap.Error(err))
	}
}
