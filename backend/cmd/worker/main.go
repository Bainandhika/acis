package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Bainandhika/acis/backend/internal/config"
	"github.com/Bainandhika/acis/backend/internal/domain/notificationcenter"
	"github.com/Bainandhika/acis/backend/internal/events"
	"github.com/Bainandhika/acis/backend/internal/infrastructure/database"
	"github.com/Bainandhika/acis/backend/internal/infrastructure/kafka"
	"github.com/Bainandhika/acis/backend/internal/infrastructure/metrics"
	notificationv1 "github.com/Bainandhika/acis/backend/internal/pb/notificationv1"
	"github.com/Bainandhika/acis/backend/internal/shared/httputil"
	"github.com/Bainandhika/acis/backend/internal/shared/logger"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
)

func main() {
	cfg, err := config.Load("acis-config.yaml")
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	logger.Init(cfg.Log.Dir, cfg.Log.Level)
	defer logger.Close()

	db, err := database.NewConnection(cfg.AdminDSN())
	if err != nil {
		log.Fatalf("Failed to initialize worker database pool: %v", err)
	}
	defer db.Close()

	metrics.RegisterDBPools(map[string]*sql.DB{
		"worker_admin": db.AdminDB().DB,
	})

	var redisClient *redis.Client
	if cfg.Redis.URL != "" {
		if opt, err := redis.ParseURL(cfg.Redis.URL); err == nil {
			redisClient = redis.NewClient(opt)
		}
	}
	if redisClient == nil {
		redisAddr := fmt.Sprintf("%s:%s", cfg.Redis.Host, cfg.Redis.Port)
		if cfg.Redis.Host == "" || cfg.Redis.Port == "" {
			redisAddr = "localhost:6379"
		}
		redisClient = redis.NewClient(&redis.Options{
			Addr:     redisAddr,
			Password: cfg.Redis.Password,
			DB:       cfg.Redis.DB,
		})
	}
	defer redisClient.Close()

	store := notificationcenter.NewStore(db, redisClient)

	// 1. gRPC Server (NotificationService for acis_api S2S queries)
	grpcPort := cfg.Server.GRPCPort
	lis, err := net.Listen("tcp", fmt.Sprintf(":%s", grpcPort))
	if err != nil {
		log.Fatalf("Failed to listen gRPC port %s: %v", grpcPort, err)
	}

	grpcSrv := grpc.NewServer(
		grpc.ChainUnaryInterceptor(
			notificationcenter.TraceUnaryInterceptor(),
			notificationcenter.InternalSecretUnaryInterceptor(cfg.Internal.Secret),
		),
	)
	notificationv1.RegisterNotificationServiceServer(grpcSrv, notificationcenter.NewGRPCServer(store))

	go func() {
		slog.Info("ACIS Notification gRPC Server starting", slog.String("port", grpcPort))
		if err := grpcSrv.Serve(lis); err != nil {
			log.Fatalf("gRPC serve failed: %v", err)
		}
	}()

	// 2. HTTP Observability Server (/metrics + /healthz)
	obsMux := http.NewServeMux()
	obsMux.Handle("GET /metrics", promhttp.Handler())
	obsMux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := db.PingContext(ctx); err != nil {
			httputil.WriteJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unhealthy", "error": err.Error()})
			return
		}
		httputil.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "acis_worker"})
	})

	obsSrv := &http.Server{
		Addr:    fmt.Sprintf(":%s", cfg.Server.WorkerObservabilityPort),
		Handler: obsMux,
	}
	go func() {
		slog.Info("ACIS Worker observability server starting", slog.String("port", cfg.Server.WorkerObservabilityPort))
		if err := obsSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Worker observability server failed: %v", err)
		}
	}()

	// 3. Apache Kafka Consumer + DLQ Producer
	dlqProducer := kafka.NewProducer(cfg.Kafka.Brokers(), events.TopicEventsDLQ)
	defer dlqProducer.Close()

	consumer := kafka.NewConsumer(cfg.Kafka.Brokers(), "acis-event-worker", store, redisClient, dlqProducer)
	defer consumer.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() {
		if err := consumer.Run(ctx); err != nil {
			slog.Error("Kafka consumer exited with error", slog.Any("error", err))
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	slog.Info("Shutting down ACIS Worker...")
	cancel()
	grpcSrv.GracefulStop()

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()
	_ = obsSrv.Shutdown(shutdownCtx)
	slog.Info("ACIS Worker exited cleanly")
}
