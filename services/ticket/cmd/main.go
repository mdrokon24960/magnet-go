package main

import (
	"context"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/magnet/infra/config"
	"github.com/magnet/infra/db"
	"github.com/magnet/infra/logger"
	"github.com/magnet/infra/mq"
	pb "github.com/magnet/infra/proto"
	"github.com/magnet/ticket/app"
	"github.com/magnet/ticket/repository"
	"github.com/magnet/ticket/transport"
	"google.golang.org/grpc"
)

func main() {
	log := logger.New("ticket")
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

	// ── RabbitMQ ──────────────────────────────────────────────────────────────
	mqClient, err := mq.NewWithRetry(ctx, cfg.RabbitMQURL, mq.RetryConfig{})
	if err != nil {
		log.Fatal().Err(err).Msg("rabbitmq: failed to connect")
	}
	defer mqClient.Close()
	log.Info().Msg("rabbitmq: connected")

	// ── Application layer ─────────────────────────────────────────────────────
	repo := repository.New(dbClient.Pool())
	ticketApp := app.NewTicketApp(repo, mqClient)

	// ── gRPC server ───────────────────────────────────────────────────────────
	grpcServer := grpc.NewServer()
	pb.RegisterTicketServiceServer(grpcServer, transport.NewGRPCServer(ticketApp))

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

	// ── HTTP server (customer-facing REST) ────────────────────────────────────
	jwtSecret := cfg.JWTSecret
	httpSrv := transport.NewHTTPServer(ticketApp, jwtSecret)
	server := &http.Server{Addr: ":" + cfg.HTTPPort, Handler: httpSrv.SetupRoutes()}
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
		log.Error().Err(err).Msg("http: shutdown error")
	}
	log.Info().Msg("shutdown complete")
}
