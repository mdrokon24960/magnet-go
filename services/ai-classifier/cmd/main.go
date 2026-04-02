package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/magnet/ai-classifier/app"
	"github.com/magnet/ai-classifier/domain"
	"github.com/magnet/infra/config"
	"github.com/magnet/infra/logger"
	"github.com/magnet/infra/mq"
	pb "github.com/magnet/infra/proto"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type staticRegistry struct{ slug string }

func (s *staticRegistry) GetActiveModel() (string, error)              { return s.slug, nil }
func (s *staticRegistry) GetModelSlug(id string) (string, error)       { return s.slug, nil }
func (s *staticRegistry) ListModels() ([]domain.AIModel, error)        { return nil, nil }
func (s *staticRegistry) SetActive(id string) error                    { return nil }
func (s *staticRegistry) RecordMetrics(slug string, suc bool, lat float64) {}

func main() {
	log := logger.New("ai-classifier")
	cfg, err := config.Load()
	if err != nil {
		log.Fatal().Err(err).Msg("failed to load config")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// ── RabbitMQ ──────────────────────────────────────────────────────────────
	mqClient, err := mq.NewWithRetry(ctx, cfg.RabbitMQURL, mq.RetryConfig{})
	if err != nil {
		log.Fatal().Err(err).Msg("rabbitmq: failed to connect")
	}
	defer mqClient.Close()
	log.Info().Msg("rabbitmq: connected")

	tkConn, err := grpc.NewClient(cfg.TicketGRPC, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatal().Err(err).Str("addr", cfg.TicketGRPC).Msg("ticket grpc: dial failed")
	}
	defer tkConn.Close()
	log.Info().Str("addr", cfg.TicketGRPC).Msg("ticket grpc: connected")

	idConn, err := grpc.NewClient(cfg.IdentityGRPC, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatal().Err(err).Str("addr", cfg.IdentityGRPC).Msg("identity grpc: dial failed")
	}
	defer idConn.Close()
	log.Info().Str("addr", cfg.IdentityGRPC).Msg("identity grpc: connected")

	ticketSvc := pb.NewTicketServiceClient(tkConn)
	identitySvc := pb.NewIdentityServiceClient(idConn)

	// ── Application ───────────────────────────────────────────────────────────
	registry := &staticRegistry{slug: "liquid/lfm-2.5-1.2b-instruct:free"}
	openRouter := app.NewOpenRouterClient(cfg.OpenRouterAPIKey)
	classifier := app.NewClassifier(openRouter, ticketSvc, identitySvc, registry, mqClient)

	if err := mqClient.Consume(mq.QueueCreated, classifier.ProcessTicket); err != nil {
		log.Fatal().Err(err).Str("queue", mq.QueueCreated).Msg("rabbitmq: consumer failed")
	}
	if err := mqClient.Consume(mq.QueueStatusChanged, classifier.ProcessStatusChange); err != nil {
		log.Fatal().Err(err).Str("queue", mq.QueueStatusChanged).Msg("rabbitmq: status_changed consumer failed")
	}
	log.Info().Msg("rabbitmq: consumers started")

	<-ctx.Done()
	log.Info().Msg("shutdown complete")
}
