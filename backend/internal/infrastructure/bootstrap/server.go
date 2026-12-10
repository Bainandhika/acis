package bootstrap

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Bainandhika/acis/backend/internal/config"
	"github.com/Bainandhika/acis/backend/internal/domain/authentication"
	"github.com/Bainandhika/acis/backend/internal/domain/family"
	"github.com/Bainandhika/acis/backend/internal/domain/notificationcenter"
	"github.com/Bainandhika/acis/backend/internal/domain/transaction"
	"github.com/Bainandhika/acis/backend/internal/events"
	"github.com/Bainandhika/acis/backend/internal/infrastructure/database"
	"github.com/Bainandhika/acis/backend/internal/infrastructure/kafka"
	"github.com/Bainandhika/acis/backend/internal/infrastructure/metrics"
	"github.com/Bainandhika/acis/backend/internal/infrastructure/middleware"
	"github.com/Bainandhika/acis/backend/internal/infrastructure/notification"
	"github.com/Bainandhika/acis/backend/internal/infrastructure/worker"
	"github.com/Bainandhika/acis/backend/internal/shared/cache"
	"github.com/Bainandhika/acis/backend/internal/shared/httputil"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/redis/go-redis/v9"
)

type Server struct {
	cfg           *config.Config
	db            *database.AppDB
	redisClient   *redis.Client
	redisCache    *cache.RedisCache
	handler       http.Handler
	workerPool    *worker.WorkerPool
	poller        *worker.OutboxPoller
	kafkaProducer *kafka.Producer
	notifClient   *notificationcenter.GRPCClient
	limiter       *cache.TokenBucketLimiter
}

func NewServer(cfg *config.Config, db *database.AppDB) *Server {
	// Register PostgreSQL Dual-Pool stats with Prometheus
	metrics.RegisterDBPools(map[string]*sql.DB{
		"user_rls": db.UserDB().DB,
		"admin":    db.AdminDB().DB,
	})

	// Initialize Redis Client (fail-open if unreachable)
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

	generalLimiter := cache.NewTokenBucketLimiter(60, 120, 5*time.Minute)

	s := &Server{
		cfg:         cfg,
		db:          db,
		redisClient: redisClient,
		redisCache:  cache.NewRedisCache(redisClient),
		limiter:     generalLimiter,
	}

	s.setupRoutes()
	return s
}

func (s *Server) setupRoutes() {
	// 1. Outbox -> Apache Kafka Producer Relay
	outboxRepo := notification.NewOutboxRepository(s.db)
	s.kafkaProducer = kafka.NewProducer(s.cfg.Kafka.Brokers(), events.TopicEvents)
	s.workerPool = worker.NewWorkerPool(outboxRepo, 3, 100)

	publishOutbox := func(ctx context.Context, job notification.NotificationJob) error {
		ev := events.DomainEvent{
			EventID:    job.ID,
			EventType:  job.Channel,
			FamilyID:   job.Recipient,
			TraceID:    middleware.TraceIDFromContext(ctx),
			OccurredAt: job.CreatedAt,
			Payload:    job.Payload,
		}
		return s.kafkaProducer.PublishDomainEvent(ctx, ev)
	}
	for _, evType := range []string{
		events.EventWalletLowBalance,
		events.EventProposalCreated,
		events.EventProposalApproved,
		events.EventProposalRejected,
	} {
		s.workerPool.RegisterHandler(evType, publishOutbox)
	}
	s.workerPool.Start(context.Background())

	s.poller = worker.NewOutboxPoller(outboxRepo, s.workerPool, 5*time.Second, 50)
	s.poller.Start(context.Background())

	// 2. Notification Worker gRPC Client (fail-open on GET)
	notifClient, err := notificationcenter.NewGRPCClient(s.cfg.Worker.GRPCAddr, s.cfg.Internal.Secret)
	if err != nil {
		slog.Warn("Failed to initialize Notification gRPC client (notifications will degrade gracefully)", slog.Any("error", err))
	} else {
		s.notifClient = notifClient
	}

	// 3. Auth Middleware (JWKS in release, Ephemeral ES256 JWKS fallback in local dev)
	var authMW *middleware.SupabaseAuthMiddleware
	if s.cfg.Supabase.JWKSURL != "" {
		authMW, err = middleware.NewSupabaseAuthMiddleware(context.Background(), s.cfg.Supabase.JWKSURL)
		if err != nil {
			log.Fatalf("Failed to initialize Supabase Auth JWKS middleware: %v", err)
		}
	} else {
		if s.cfg.Server.Mode == "release" {
			log.Fatal("SUPABASE_JWKS_URL is required when server.mode is release")
		}
		authMW, err = middleware.NewEphemeralDevAuthMiddleware()
		if err != nil {
			log.Fatalf("Failed to initialize Ephemeral ES256 Dev Auth: %v", err)
		}
	}

	// 4. Domain Modules Dependency Injection
	authRepo := authentication.NewRepository(s.db)
	authSvc := authentication.NewService(authRepo)
	authHandler := authentication.NewAuthHandler(authSvc, authMW, s.redisCache)

	familyRepo := family.NewRepository(s.db)
	familySvc := family.NewService(familyRepo, s.db, s.redisCache)
	familyHandler := family.NewHandler(familySvc)

	txRepo := transaction.NewRepository(s.db)
	txSvc := transaction.NewService(txRepo, outboxRepo, s.db, s.redisCache, s.poller)
	txHandler := transaction.NewHandler(txSvc)

	var notifClientIface notificationcenter.Client
	if s.notifClient != nil {
		notifClientIface = s.notifClient
	}
	notifHandler := notificationcenter.NewHTTPHandler(notifClientIface)

	// 5. Pure Go 1.22+ net/http ServeMux
	mux := http.NewServeMux()

	// Observability & Health
	mux.Handle("GET /metrics", promhttp.Handler())
	mux.HandleFunc("GET /api/v1/health", s.handleHealth)

	// Local Demo Auth Minting (non-release only when SUPABASE_JWKS_URL is empty)
	if authMW.IsDevMode() {
		mux.HandleFunc("POST /api/v1/dev/demo-session", authHandler.DemoSession)
	}

	requireAuth := authMW.Handler()
	requireFamily := func(next http.Handler) http.Handler {
		return httputil.Chain(next, requireAuth, middleware.FamilyContextMiddleware(s.db, s.redisCache))
	}
	requireAdmin := func(next http.Handler) http.Handler {
		return httputil.Chain(next, requireAuth, middleware.FamilyContextMiddleware(s.db, s.redisCache), middleware.RequireRole("admin"))
	}

	// Auth Routes
	mux.Handle("POST /api/v1/auth/provision", requireAuth(http.HandlerFunc(authHandler.Provision)))
	mux.Handle("GET /api/v1/auth/me", requireAuth(http.HandlerFunc(authHandler.Me)))

	// Family Setup (authenticated, no family context required yet)
	mux.Handle("POST /api/v1/family", requireAuth(http.HandlerFunc(familyHandler.CreateFamily)))
	mux.Handle("POST /api/v1/family/join", requireAuth(http.HandlerFunc(familyHandler.JoinFamily)))
	mux.Handle("GET /api/v1/family/me", requireAuth(http.HandlerFunc(familyHandler.GetMyFamily)))

	// Family Protected Routes
	mux.Handle("PATCH /api/v1/family", requireAdmin(http.HandlerFunc(familyHandler.UpdateFamily)))
	mux.Handle("PATCH /api/v1/family/settings", requireAdmin(http.HandlerFunc(familyHandler.UpdateSettings)))
	mux.Handle("POST /api/v1/family/wallets", requireAdmin(http.HandlerFunc(familyHandler.CreateWallet)))
	mux.Handle("PATCH /api/v1/family/wallets/{id}", requireAdmin(http.HandlerFunc(familyHandler.UpdateWallet)))
	mux.Handle("DELETE /api/v1/family/wallets/{id}", requireAdmin(http.HandlerFunc(familyHandler.DeleteWallet)))
	mux.Handle("GET /api/v1/family/wallets", requireFamily(http.HandlerFunc(familyHandler.GetWallets)))
	mux.Handle("DELETE /api/v1/family/members/{id}", requireAdmin(http.HandlerFunc(familyHandler.RemoveMember)))

	// Transaction & Proposal Routes
	mux.Handle("POST /api/v1/transaction", requireAdmin(http.HandlerFunc(txHandler.CreateTransaction)))
	mux.Handle("PATCH /api/v1/transaction/{id}", requireAdmin(http.HandlerFunc(txHandler.UpdateTransaction)))
	mux.Handle("DELETE /api/v1/transaction/{id}", requireAdmin(http.HandlerFunc(txHandler.DeleteTransaction)))
	mux.Handle("GET /api/v1/transaction", requireFamily(http.HandlerFunc(txHandler.GetTransactions)))
	mux.Handle("POST /api/v1/transaction/proposals", requireFamily(http.HandlerFunc(txHandler.CreateProposal)))
	mux.Handle("GET /api/v1/transaction/proposals", requireFamily(http.HandlerFunc(txHandler.GetProposals)))
	mux.Handle("POST /api/v1/transaction/proposals/{id}/approve", requireAdmin(http.HandlerFunc(txHandler.ApproveProposal)))
	mux.Handle("POST /api/v1/transaction/proposals/{id}/reject", requireAdmin(http.HandlerFunc(txHandler.RejectProposal)))

	// Notifications (S2S gRPC -> acis_worker, fail-open on GET)
	mux.Handle("GET /api/v1/notifications", requireFamily(http.HandlerFunc(notifHandler.List)))
	mux.Handle("PATCH /api/v1/notifications/read-all", requireFamily(http.HandlerFunc(notifHandler.MarkAllRead)))

	// Global Stdlib Middleware Chain
	s.handler = httputil.Chain(
		mux,
		middleware.RecoveryMiddleware(),
		middleware.SecurityHeadersMiddleware(),
		middleware.CORSMiddleware(s.cfg.CORS.AllowedOrigins),
		middleware.TraceID(),
		middleware.MetricsMiddleware(),
		middleware.RequestSizeLimiter(1<<20),
		middleware.TimeoutMiddleware(15*time.Second),
		middleware.NativeRateLimitMiddleware(s.limiter),
	)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	dbStatus := "healthy"
	startDB := time.Now()
	if err := s.db.PingContext(ctx); err != nil {
		dbStatus = fmt.Sprintf("unhealthy: %v", err)
	}
	dbLatencyMs := time.Since(startDB).Milliseconds()

	redisStatus := "healthy"
	startRedis := time.Now()
	if err := s.redisClient.Ping(ctx).Err(); err != nil {
		redisStatus = fmt.Sprintf("unhealthy: %v", err)
	}
	redisLatencyMs := time.Since(startRedis).Milliseconds()

	statusCode := http.StatusOK
	if dbStatus != "healthy" {
		statusCode = http.StatusServiceUnavailable
	}

	httputil.WriteJSON(w, statusCode, map[string]any{
		"status":      "ok",
		"version":     "3.0.0",
		"environment": s.cfg.Server.Mode,
		"database": map[string]any{
			"status":     dbStatus,
			"latency_ms": dbLatencyMs,
		},
		"redis": map[string]any{
			"status":     redisStatus,
			"latency_ms": redisLatencyMs,
		},
	})
}

func (s *Server) Start() error {
	port := s.cfg.Server.Port
	if port == "" {
		port = "8080"
	}

	srv := &http.Server{
		Addr:         fmt.Sprintf(":%s", port),
		Handler:      s.handler,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		slog.Info("ACIS API server starting (pure net/http)",
			slog.String("port", port),
			slog.String("mode", s.cfg.Server.Mode),
		)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Listen: %s\n", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	slog.Info("Shutting down ACIS API server...")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("Server forced to shutdown: %v", err)
	}
	if s.poller != nil {
		s.poller.Stop()
	}
	if s.workerPool != nil {
		s.workerPool.Stop()
	}
	if s.kafkaProducer != nil {
		_ = s.kafkaProducer.Close()
	}
	if s.notifClient != nil {
		_ = s.notifClient.Close()
	}
	if s.limiter != nil {
		s.limiter.Close()
	}
	if s.redisClient != nil {
		_ = s.redisClient.Close()
	}

	slog.Info("ACIS API server exited cleanly")
	return nil
}
