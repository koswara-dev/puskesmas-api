package main

import (
	"fmt"
	"net"
	"os"
	"strconv"

	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"master-srv/internal/master"
	"master-srv/internal/route"
	"master-srv/pb/authpb"
	"master-srv/pb/masterpb"
	"master-srv/pb/notificationpb"
	"master-srv/pkg/database"
	"master-srv/pkg/middleware"
)

// @title           Puskesmas Master Service API
// @version         1.0
// @description     Master Data Multi-Tenant (Pasien, Poli, Dokter) dengan RBAC dan gRPC.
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

	if os.Getenv("APP_ENV") != "production" && (os.Getenv("RUN_AUTO_MIGRATE") == "true" || !db.Migrator().HasTable(&master.Tenant{})) {
		if err := db.AutoMigrate(&master.Tenant{}, &master.User{}, &master.Clinic{}, &master.Doctor{}, &master.Patient{}); err != nil {
			log.Fatal("gagal migrasi tabel master", zap.Error(err))
		}
	}

	authGRPCAddr := os.Getenv("AUTH_GRPC_ADDR")
	if authGRPCAddr == "" {
		authGRPCAddr = "localhost:9083"
	}
	internalKey := os.Getenv("INTERNAL_SERVICE_KEY")
	if internalKey == "" {
		internalKey = "puskesmas-internal-secret"
	}

	authConn, err := grpc.NewClient(authGRPCAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatal("gagal membuat koneksi gRPC ke auth-srv", zap.Error(err))
	}
	defer func() { _ = authConn.Close() }()

	authPBClient := authpb.NewAuthServiceClient(authConn)
	authClient := middleware.NewGRPCAuthClient(authPBClient, internalKey)
	auditClient := master.NewGRPCAuditClient(authPBClient, internalKey)

	patientRepo := master.NewPatientRepository(db)
	clinicRepo := master.NewClinicRepository(db)
	doctorRepo := master.NewDoctorRepository(db)
	masterSvc := master.NewService(patientRepo, clinicRepo, doctorRepo)
	masterHandler := master.NewHandler(masterSvc, auditClient)

	notifGRPCAddr := os.Getenv("NOTIFICATION_GRPC_ADDR")
	if notifGRPCAddr == "" {
		notifGRPCAddr = "localhost:9084"
	}
	var notifyClient master.NotificationClient
	notifConn, err := grpc.NewClient(notifGRPCAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Warn("gagal membuat koneksi gRPC ke notification-srv (lanjut tanpa notifikasi)", zap.Error(err))
	} else {
		defer func() { _ = notifConn.Close() }()
		notifyClient = master.NewGRPCNotificationClient(notificationpb.NewNotificationServiceClient(notifConn), internalKey, log)
	}

	workerCount := 4
	if wcStr := os.Getenv("IMPORT_WORKER_COUNT"); wcStr != "" {
		if parsed, err := strconv.Atoi(wcStr); err == nil && parsed > 0 {
			workerCount = parsed
		}
	}
	importer := master.NewPatientImportManager(patientRepo, notifyClient, auditClient, log, workerCount)
	masterHandler.SetImporter(importer)

	grpcPort := os.Getenv("MASTER_GRPC_PORT")
	if grpcPort == "" {
		grpcPort = "9081"
	}
	lis, err := net.Listen("tcp", ":"+grpcPort)
	if err != nil {
		log.Fatal("gagal membuka port gRPC master-srv", zap.String("port", grpcPort), zap.Error(err))
	}
	grpcServer := grpc.NewServer(
		grpc.UnaryInterceptor(master.UnaryAuthAndLogInterceptor(internalKey, log)),
	)
	masterpb.RegisterMasterServiceServer(grpcServer, master.NewGRPCServer(masterSvc))

	go func() {
		log.Info("master-srv gRPC listening", zap.String("port", grpcPort))
		if err := grpcServer.Serve(lis); err != nil {
			log.Fatal("gagal menjalankan gRPC server", zap.Error(err))
		}
	}()

	httpPort := os.Getenv("MASTER_PORT")
	if httpPort == "" {
		httpPort = os.Getenv("PORT")
	}
	if httpPort == "" {
		httpPort = "8081"
	}

	router := route.NewRouter(masterHandler, authClient, log)
	log.Info("master-srv HTTP listening", zap.String("port", httpPort))
	if err := router.Run(fmt.Sprintf(":%s", httpPort)); err != nil {
		log.Fatal("gagal menjalankan HTTP server", zap.Error(err))
	}
}
