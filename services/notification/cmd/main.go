package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/magnet/infra/config"
	"github.com/magnet/infra/logger"
	"github.com/magnet/infra/mq"
	"github.com/magnet/notification/handler"
	"github.com/magnet/notification/mailer"
)

func main() {
	log := logger.New("notification")
	cfg, err := config.Load()
	if err != nil {
		log.Fatal().Err(err).Msg("failed to load config")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// ── SMTP mailer ───────────────────────────────────────────────────────────
	m := mailer.New(mailer.Config{
		Host:     cfg.SMTPHost,
		Port:     cfg.SMTPPort,
		User:     cfg.SMTPUser,
		Password: cfg.SMTPPassword,
		From:     cfg.SMTPFrom,
		TLS:      cfg.SMTPTLS,
	})

	appBaseURL := cfg.AppBaseURL
	if appBaseURL == "" {
		appBaseURL = "http://localhost"
	}

	h := handler.New(m, appBaseURL, log)

	// ── RabbitMQ consumers ────────────────────────────────────────────────────
	mqClient, err := mq.NewWithRetry(ctx, cfg.RabbitMQURL, mq.RetryConfig{})
	if err != nil {
		log.Fatal().Err(err).Msg("rabbitmq: failed to connect")
	}
	defer mqClient.Close()
	log.Info().Msg("rabbitmq: connected")

	consumers := []struct {
		queue   string
		handler func([]byte) error
	}{
		{mq.QueueUserRegistered, h.HandleUserRegistered},
		{mq.QueueUserLogin, h.HandleUserLogin},
		{mq.QueueRoleAssigned, h.HandleRoleAssigned},
		{mq.QueueTicketFeedback, h.HandleTicketStatusUpdate},
	}
	for _, c := range consumers {
		if err := mqClient.Consume(c.queue, c.handler); err != nil {
			log.Fatal().Err(err).Str("queue", c.queue).Msg("rabbitmq: consumer start failed")
		}
		log.Info().Str("queue", c.queue).Msg("rabbitmq: consumer started")
	}

	log.Info().
		Str("smtp_host", cfg.SMTPHost).
		Int("smtp_port", cfg.SMTPPort).
		Msg("notification service ready")

	<-ctx.Done()
	log.Info().Msg("shutdown complete")
}
