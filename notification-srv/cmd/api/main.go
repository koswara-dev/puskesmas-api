package main

import (
	"fmt"
	"net"
	"os"

	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"notification-srv/internal/notification"
	"notification-srv/internal/route"
	"notification-srv/pb/authpb"
	"notification-srv/pb/notificationpb"
	"notification-srv/pkg/database"
	"notification-srv/pkg/middleware"
)

// @title           Puskesmas Notification Service API
// @version         1.0
// @description     Real-time Notification Service menggunakan Server-Sent Events (SSE) dan gRPC per Tenant.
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
		log.Fatal("gagal terhubung gRPC ke auth-srv", zap.Error(err))
	}
	defer func() { _ = authConn.Close() }()

	authClient := middleware.NewGRPCAuthClient(authpb.NewAuthServiceClient(authConn), internalKey)
	broker := notification.NewBroker()
	handler := notification.NewHandler(broker)

	grpcPort := os.Getenv("NOTIFICATION_GRPC_PORT")
	if grpcPort == "" {
		grpcPort = "9084"
	}
	lis, err := net.Listen("tcp", ":"+grpcPort)
	if err != nil {
		log.Fatal("gagal membuka port gRPC notification-srv", zap.String("port", grpcPort), zap.Error(err))
	}
	grpcServer := grpc.NewServer(
		grpc.UnaryInterceptor(notification.UnaryAuthAndLogInterceptor(internalKey, log)),
	)
	notificationpb.RegisterNotificationServiceServer(grpcServer, notification.NewGRPCServer(broker))

	go func() {
		log.Info("notification-srv gRPC listening", zap.String("port", grpcPort))
		if err := grpcServer.Serve(lis); err != nil {
			log.Fatal("gagal menjalankan gRPC server", zap.Error(err))
		}
	}()

	httpPort := os.Getenv("NOTIFICATION_PORT")
	if httpPort == "" {
		httpPort = os.Getenv("PORT")
	}
	if httpPort == "" {
		httpPort = "8084"
	}

	router := route.NewRouter(handler, authClient, log)
	log.Info("notification-srv HTTP listening", zap.String("port", httpPort))
	if err := router.Run(fmt.Sprintf(":%s", httpPort)); err != nil {
		log.Fatal("gagal menjalankan HTTP server", zap.Error(err))
	}
}
