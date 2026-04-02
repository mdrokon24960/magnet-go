package main

import (
	"context"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/magnet/identity/app"
	"github.com/magnet/identity/repository"
	"github.com/magnet/identity/transport"
	"github.com/magnet/infra/cache"
	"github.com/magnet/infra/config"
	"github.com/magnet/infra/db"
	"github.com/magnet/infra/logger"
	"github.com/magnet/infra/mq"
	pb "github.com/magnet/infra/proto"
	"google.golang.org/grpc"
)

func main() {
	log := logger.New("identity")
	cfg, err := config.Load()
	if err != nil {
		log.Fatal().Err(err).Msg("failed to load config")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// ── Postgres ──────────────────────────────────────────────────────────────
	dbClient, err := db.New(ctx, cfg.DatabaseURL, db.Config{})
	if err != nil {
		log.Fatal().Err(err).Msg("postgres: failed to connect")
	}
	defer dbClient.Close()
	log.Info().Msg("postgres: connected")

	// ── Redis (optional) ──────────────────────────────────────────────────────
	var redisClient *cache.Client
	var appCache app.Cache
	if cfg.RedisURL != "" {
		rc, err := cache.New(cfg.RedisURL)
		if err != nil {
			log.Warn().Err(err).Msg("redis: unavailable – caching/rate-limiting disabled")
		} else {
			redisClient = rc
			appCache = rc
			defer redisClient.Close()
			log.Info().Msg("redis: connected")
		}
	}

	// ── RabbitMQ (optional) ───────────────────────────────────────────────────
	var pub app.Publisher
	if cfg.RabbitMQURL != "" {
		mqClient, err := mq.NewWithRetry(ctx, cfg.RabbitMQURL, mq.RetryConfig{})
		if err != nil {
			log.Warn().Err(err).Msg("rabbitmq: unavailable – notifications disabled")
		} else {
			pub = mqClient
			defer mqClient.Close()
			log.Info().Msg("rabbitmq: connected")
		}
	}

	// ── Application layer ─────────────────────────────────────────────────────
	repo := repository.New(dbClient.Pool())
	authApp := app.NewAuthApp(repo, cfg.JWTSecret, pub, appCache)
	rbacApp := app.NewRBACApp(repo, pub, appCache)

	// ── HTTP server ───────────────────────────────────────────────────────────
	httpSrv := transport.NewHTTPServer(authApp, rbacApp, cfg.JWTSecret, redisClient, redisClient)
	reqLogger := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			next.ServeHTTP(w, r)
			log.Info().Str("method", r.Method).Str("path", r.URL.Path).Dur("latency", time.Since(start)).Msg("http")
		})
	}
	server := &http.Server{
		Addr:    ":" + cfg.HTTPPort,
		Handler: reqLogger(httpSrv.SetupRoutes()),
	}

	// ── gRPC server ───────────────────────────────────────────────────────────
	grpcServer := grpc.NewServer()
	pb.RegisterIdentityServiceServer(grpcServer, transport.NewGRPCServer(authApp, rbacApp, cfg.JWTSecret))

	lis, err := net.Listen("tcp", ":"+cfg.GRPCPort)
	if err != nil {
		log.Fatal().Err(err).Msg("grpc: failed to listen")
	}
	go func() {
		log.Info().Str("port", cfg.GRPCPort).Msg("grpc: listening")
		if err := grpcServer.Serve(lis); err != nil {
			log.Fatal().Err(err).Msg("grpc: server error")
		}
	}()
	go func() {
		log.Info().Str("port", cfg.HTTPPort).Msg("http: listening")
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal().Err(err).Msg("http: server error")
		}
	}()

	<-ctx.Done()
	log.Info().Msg("shutting down gracefully…")
	grpcServer.GracefulStop()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Fatal().Err(err).Msg("http: shutdown error")
	}
	log.Info().Msg("shutdown complete")
}
