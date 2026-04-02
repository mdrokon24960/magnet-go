// Package mq provides RabbitMQ publisher and consumer primitives.
package mq

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

const (
	// Ticket events
	ExchangeTickets = "tickets.exchange"
	QueueCreated    = "ticket.created"
	QueueUpdated    = "ticket.updated"
	QueueClassified    = "ai.classified"
	QueueStatusChanged  = "ticket.status_changed"
	QueueTicketFeedback = "notification.ticket_updated"
	QueueCreatedDLQ     = "ticket.created.dlq"

	// Identity / auth events
	ExchangeIdentity    = "identity.exchange"
	QueueUserRegistered = "user.registered"
	QueueUserLogin      = "user.login"
	QueuePasswordReset  = "user.password_reset"
	QueueRoleAssigned   = "user.role_assigned"
)

// Client wraps an AMQP connection + channel.
type Client struct {
	conn *amqp.Connection
	ch   *amqp.Channel
	url  string
}

// New dials RabbitMQ once and declares the full exchange + queue topology.
// Use NewWithRetry when the broker might not be immediately available.
func New(url string) (*Client, error) {
	conn, err := amqp.Dial(url)
	if err != nil {
		return nil, fmt.Errorf("amqp dial: %w", err)
	}
	ch, err := conn.Channel()
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("amqp channel: %w", err)
	}
	c := &Client{conn: conn, ch: ch, url: url}
	if err := c.setup(); err != nil {
		c.Close()
		return nil, fmt.Errorf("amqp topology setup: %w", err)
	}
	return c, nil
}

// RetryConfig controls NewWithRetry behaviour.
type RetryConfig struct {
	// MaxRetries is the number of dial attempts before giving up (default: 5).
	MaxRetries int
	// Delay is the base wait between attempts; doubles each try (default: 2s).
	Delay time.Duration
}

func defaultRetry() RetryConfig {
	return RetryConfig{MaxRetries: 5, Delay: 2 * time.Second}
}

// NewWithRetry dials RabbitMQ with exponential back-off retries.
// It is the preferred constructor in service main() functions.
func NewWithRetry(ctx context.Context, url string, cfg RetryConfig) (*Client, error) {
	if cfg.MaxRetries == 0 {
		cfg = defaultRetry()
	}
	delay := cfg.Delay
	var lastErr error

	for attempt := 1; attempt <= cfg.MaxRetries; attempt++ {
		c, err := New(url)
		if err == nil {
			return c, nil
		}
		lastErr = err
		if attempt == cfg.MaxRetries {
			break
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("mq: context cancelled while connecting: %w", ctx.Err())
		case <-time.After(delay):
			delay *= 2
		}
	}
	return nil, fmt.Errorf("mq: failed to connect after %d attempts: %w", cfg.MaxRetries, lastErr)
}

// ── Topology setup ────────────────────────────────────────────────────────────

func (c *Client) setup() error {
	// ── Ticket exchange ───────────────────────────────────────────────────────
	if err := c.ch.ExchangeDeclare(ExchangeTickets, "topic", true, false, false, false, nil); err != nil {
		return err
	}
	ticketQueues := []struct{ name, key string }{
		{QueueCreated, "ticket.created"},
		{QueueUpdated, "ticket.updated"},
		{QueueClassified, "ai.classified"},
		{QueueStatusChanged, "ticket.status_changed"},
	}
	for _, q := range ticketQueues {
		args := amqp.Table{"x-dead-letter-exchange": "", "x-dead-letter-routing-key": QueueCreatedDLQ}
		if _, err := c.ch.QueueDeclare(q.name, true, false, false, false, args); err != nil {
			return err
		}
		if err := c.ch.QueueBind(q.name, q.key, ExchangeTickets, false, nil); err != nil {
			return err
		}
	}
	// Ticket DLQ
	if _, err := c.ch.QueueDeclare(QueueCreatedDLQ, true, false, false, false, nil); err != nil {
		return err
	}

	// ── Identity exchange ─────────────────────────────────────────────────────
	if err := c.ch.ExchangeDeclare(ExchangeIdentity, "topic", true, false, false, false, nil); err != nil {
		return err
	}
	identityQueues := []struct{ name, key string }{
		{QueueUserRegistered, "user.registered"},
		{QueueUserLogin, "user.login"},
		{QueuePasswordReset, "user.password_reset"},
		{QueueRoleAssigned, "user.role_assigned"},
		{QueueTicketFeedback, "notification.ticket_updated"},
	}
	for _, q := range identityQueues {
		if _, err := c.ch.QueueDeclare(q.name, true, false, false, false, nil); err != nil {
			return err
		}
		if err := c.ch.QueueBind(q.name, q.key, ExchangeIdentity, false, nil); err != nil {
			return err
		}
	}
	return nil
}

// ── Publish ───────────────────────────────────────────────────────────────────

// Publish serialises payload as JSON and routes via the tickets topic exchange.
func (c *Client) Publish(ctx context.Context, routingKey string, payload any) error {
	return c.PublishToExchange(ctx, ExchangeTickets, routingKey, payload)
}

// PublishToExchange serialises payload as JSON and routes to any named exchange.
func (c *Client) PublishToExchange(ctx context.Context, exchange, routingKey string, payload any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return c.ch.PublishWithContext(ctx, exchange, routingKey, false, false, amqp.Publishing{
		ContentType:  "application/json",
		DeliveryMode: amqp.Persistent,
		Timestamp:    time.Now(),
		Body:         body,
	})
}

// ── Consume ───────────────────────────────────────────────────────────────────

// Consume starts a manual-ack consumer on queue. Handler returning an error
// nacks the message, routing it to the DLQ.
func (c *Client) Consume(queue string, handler func([]byte) error) error {
	msgs, err := c.ch.Consume(queue, "", false, false, false, false, nil)
	if err != nil {
		return err
	}
	go func() {
		for d := range msgs {
			if err := handler(d.Body); err != nil {
				_ = d.Nack(false, false) // → DLQ
			} else {
				_ = d.Ack(false)
			}
		}
	}()
	return nil
}

// ── Health ────────────────────────────────────────────────────────────────────

// Ping checks whether the underlying AMQP connection is still alive.
func (c *Client) Ping() error {
	if c.conn == nil || c.conn.IsClosed() {
		return fmt.Errorf("mq: connection is closed")
	}
	return nil
}

// IsHealthy returns true when the connection is open.
func (c *Client) IsHealthy() bool { return c.Ping() == nil }

// HealthCheck returns a descriptive status map for /healthz endpoints.
func (c *Client) HealthCheck() map[string]any {
	status := "ok"
	if err := c.Ping(); err != nil {
		status = "degraded: " + err.Error()
	}
	return map[string]any{
		"status": status,
		"url":    redactURL(c.url),
	}
}

// ── Lifecycle ─────────────────────────────────────────────────────────────────

// Close shuts down the channel and connection.
func (c *Client) Close() {
	if c.ch != nil {
		c.ch.Close()
	}
	if c.conn != nil {
		c.conn.Close()
	}
}

// redactURL removes credentials from an AMQP URL for safe logging.
func redactURL(raw string) string {
	// amqp://user:pass@host:port/vhost → amqp://***@host:port/vhost
	for i := 0; i < len(raw); i++ {
		if raw[i] == '@' {
			prefix := "amqp://"
			if len(raw) > 5 && raw[:5] == "amqps" {
				prefix = "amqps://"
			}
			return prefix + "***" + raw[i:]
		}
	}
	return raw
}
