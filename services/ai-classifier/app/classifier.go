package app

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/magnet/ai-classifier/domain"
	"github.com/magnet/infra/logger"
	"github.com/rs/zerolog/log"
	"github.com/magnet/infra/mq"
	pb "github.com/magnet/infra/proto"
)

// Classifier orchestrates the MQ pull, AI request, and gRPC push.
type Classifier struct {
	client       *OpenRouterClient
	ticketGRPC   pb.TicketServiceClient
	identityGRPC pb.IdentityServiceClient
	registry     domain.ModelRegistry
	mq           *mq.Client
}

func NewClassifier(client *OpenRouterClient, ticketGRPC pb.TicketServiceClient, identityGRPC pb.IdentityServiceClient, registry domain.ModelRegistry, mqClient *mq.Client) *Classifier {
	return &Classifier{
		client:       client,
		ticketGRPC:   ticketGRPC,
		identityGRPC: identityGRPC,
		registry:     registry,
		mq:           mqClient,
	}
}

func (c *Classifier) ProcessStatusChange(msgBody []byte) error {
	log.Info().RawJSON("body", msgBody).Msg("received status change event")
	var evt struct {
		TicketID    string `json:"ticket_id"`
		Status      string `json:"status"`
		AdminPrompt string `json:"admin_prompt"`
	}
	if err := json.Unmarshal(msgBody, &evt); err != nil {
		log.Error().Err(err).Msg("failed to unmarshal status change event")
		return nil
	}
	if evt.AdminPrompt == "" {
		log.Warn().Str("ticket_id", evt.TicketID).Msg("skipping: empty admin prompt")
		return nil
	}

	// Generous timeout: AI API can be slow on free tier
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	log := logger.New("classifier").With().Str("ticket_id", evt.TicketID).Logger()
	log.Info().Str("prompt", evt.AdminPrompt).Msg("processing ticket status change")

	// Step 1: Get Ticket Details
	log.Info().Msg("step 1: fetching ticket via grpc")
	ticket, err := c.ticketGRPC.GetTicketByID(ctx, &pb.GetTicketRequest{TicketId: evt.TicketID})
	if err != nil {
		log.Error().Err(err).Msg("step 1 FAILED: could not fetch ticket")
		return err
	}
	log.Info().Str("title", ticket.Title).Msg("step 1 OK: ticket fetched")

	// Step 2: Call AI to generate the email draft
	modelSlug, _ := c.registry.GetActiveModel()
	systemPrompt := "You are a professional customer support agent. Write a short, empathetic email response to a customer based on the admin's note. Output ONLY the email body text, no subject line, no greeting formatting."
	userPrompt := fmt.Sprintf("Ticket Title: %s\nNew Status: %s\nAdmin Note: %s\n\nWrite the customer email now:", ticket.Title, evt.Status, evt.AdminPrompt)

	log.Info().Str("model", modelSlug).Msg("step 2: calling AI model")
	feedback, latencyMs, err := c.client.GenerateRaw(ctx, modelSlug, systemPrompt, userPrompt)
	if err != nil {
		log.Error().Err(err).Msg("step 2 FAILED: AI generation error")
		return err
	}
	log.Info().Float64("latency_ms", latencyMs).Int("chars", len(feedback)).Msg("step 2 OK: AI feedback generated")

	// Step 3: Store feedback via gRPC
	log.Info().Msg("step 3: saving feedback via grpc")
	_, err = c.ticketGRPC.UpdateTicketFeedback(ctx, &pb.FeedbackRequest{
		TicketId: evt.TicketID,
		Feedback: feedback,
	})
	if err != nil {
		log.Error().Err(err).Msg("step 3 FAILED: could not save feedback to ticket service")
		return err
	}
	log.Info().Msg("step 3 OK: feedback stored — awaiting admin approval before sending email")
	return nil
}

// ProcessTicket consume func bound to RabbitMQ. Returns error to optionally nack.
func (c *Classifier) ProcessTicket(msgBody []byte) error {
	var t struct {
		ID          string `json:"ID"`
		Title       string `json:"Title"`
		Description string `json:"Description"`
	}
	if err := json.Unmarshal(msgBody, &t); err != nil {
		return nil // don't return unmarshal errors (ack them) to avoid infinite DLQ loops of corrupt payloads
	}

	modelSlug, err := c.registry.GetActiveModel()
	if err != nil {
		return err // back to queue/dlq
	}

	log := logger.New("classifier").With().Str("ticket_id", t.ID).Logger()

	result, latencyMs, apiErr := c.client.Classify(context.Background(), modelSlug, t.Title, t.Description)

	if apiErr != nil {
		c.registry.RecordMetrics(modelSlug, false, 0)
		log.Error().Err(apiErr).Msg("classification failed")
		return apiErr // Returns error to MQ -> Nacks -> routes to Dead Letter Queue (DLQ)
	}
	c.registry.RecordMetrics(modelSlug, true, latencyMs)

	// Fire gRPC callback
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err = c.ticketGRPC.UpdateTicketClassification(ctx, &pb.ClassificationRequest{
		TicketId:   t.ID,
		Category:   result.Category,
		Priority:   result.Priority,
		Confidence: float32(result.Confidence),
		Tags:       result.Tags,
		Summary:    result.Summary,
		ModelSlug:  modelSlug,
	})
	if err != nil {
		log.Error().Err(err).Msg("failed pushing to gRPC")
		return err // callback failed, push back to queue (DLQ handles retry)
	}

	return nil // ACK message
}
