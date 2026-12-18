package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"time"

	"auth-srv/internal/audit"
	"auth-srv/internal/auth"
	"auth-srv/internal/route"
	"auth-srv/internal/storage"
	"auth-srv/pb/authpb"
	"auth-srv/pkg/database"
	"go.uber.org/zap"
	"google.golang.org/grpc"
)

// @title           Puskesmas Auth Service API
// @version         1.0
// @description     Autentikasi JWT, Upload Foto User (MinIO), dan Audit Trail Multi-Tenant.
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

	if os.Getenv("APP_ENV") != "production" {
		if os.Getenv("RUN_AUTO_MIGRATE") == "true" || !db.Migrator().HasTable(&auth.User{}) {
			if err := db.AutoMigrate(&auth.User{}); err != nil {
				log.Fatal("gagal migrasi tabel users", zap.Error(err))
			}
		}
		if os.Getenv("RUN_AUTO_MIGRATE") == "true" || !db.Migrator().HasTable(&audit.AuditLog{}) {
			if err := db.AutoMigrate(&audit.AuditLog{}); err != nil {
				log.Fatal("gagal migrasi tabel audit_logs", zap.Error(err))
			}
		}
	}

	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		jwtSecret = "puskesmas-dev-jwt-secret-key-min-32-chars"
	}
	internalKey := os.Getenv("INTERNAL_SERVICE_KEY")
	if internalKey == "" {
		internalKey = "puskesmas-internal-secret"
	}

	minioEndpoint := getEnv("MINIO_ENDPOINT", "localhost:9000")
	minioAccess := getEnv("MINIO_ACCESS_KEY", "minioadmin")
	minioSecret := getEnv("MINIO_SECRET_KEY", "minioadmin123")
	minioBucket := getEnv("MINIO_BUCKET", "puskesmas-users")
	minioSSL := os.Getenv("MINIO_USE_SSL") == "true"

	var objStore storage.ObjectStorage
	st, err := storage.NewMinIOStorage(context.Background(), minioEndpoint, minioAccess, minioSecret, minioBucket, minioSSL)
	if err != nil {
		log.Warn("MinIO tidak tersedia saat startup; fitur upload foto nonaktif", zap.Error(err))
	} else {
		objStore = st
	}

	userRepo := auth.NewUserRepository(db)
	auditRepo := audit.NewRepository(db)
	authSvc := auth.NewService(userRepo, auditRepo, jwtSecret, 2*time.Hour, objStore)
	authHandler := auth.NewHandler(authSvc)
	auditHandler := audit.NewHandler(auditRepo)

	grpcPort := getEnv("AUTH_GRPC_PORT", "9083")
	lis, err := net.Listen("tcp", ":"+grpcPort)
	if err != nil {
		log.Fatal("gagal membuka port gRPC auth-srv", zap.String("port", grpcPort), zap.Error(err))
	}
	grpcServer := grpc.NewServer(
		grpc.UnaryInterceptor(auth.UnaryAuthAndLogInterceptor(internalKey, log)),
	)
	authpb.RegisterAuthServiceServer(grpcServer, auth.NewGRPCServer(authSvc, auditRepo))

	go func() {
		log.Info("auth-srv gRPC listening", zap.String("port", grpcPort))
		if err := grpcServer.Serve(lis); err != nil {
			log.Fatal("gagal menjalankan gRPC server", zap.Error(err))
		}
	}()

	httpPort := os.Getenv("AUTH_PORT")
	if httpPort == "" {
		httpPort = getEnv("PORT", "8083")
	}

	router := route.NewRouter(authHandler, auditHandler, jwtSecret, log)
	log.Info("auth-srv HTTP listening", zap.String("port", httpPort))
	if err := router.Run(fmt.Sprintf(":%s", httpPort)); err != nil {
		log.Fatal("gagal menjalankan HTTP server", zap.Error(err))
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
