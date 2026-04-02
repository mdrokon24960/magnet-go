// Package db provides a verified Postgres connection pool for Magnet services.
// It mirrors the infra/cache pattern: New() pings on connect, supports retries,
// and exposes a Ping/HealthCheck for liveness probes.
package db

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Client wraps pgxpool.Pool with health-check helpers.
type Client struct {
	pool *pgxpool.Pool
	url  string
}

// Config allows tuning the pool behaviour.
type Config struct {
	// MaxConns caps the pool size (default: 10).
	MaxConns int32
	// ConnectTimeout is how long New() waits for the initial ping (default: 10s).
	ConnectTimeout time.Duration
	// MaxRetries is how many times New() retries before giving up (default: 5).
	MaxRetries int
	// RetryDelay is the base back-off between retries (default: 2s, doubles each attempt).
	RetryDelay time.Duration
}

func defaultConfig() Config {
	return Config{
		MaxConns:       10,
		ConnectTimeout: 10 * time.Second,
		MaxRetries:     5,
		RetryDelay:     2 * time.Second,
	}
}

// New connects to Postgres, verifies the connection with a ping,
// and retries up to cfg.MaxRetries times with exponential back-off.
// Pass a zero-value Config to use defaults.
func New(ctx context.Context, url string, cfg Config) (*Client, error) {
	if cfg.MaxRetries == 0 {
		cfg = defaultConfig()
	}

	poolCfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("db: parse config: %w", err)
	}
	if cfg.MaxConns > 0 {
		poolCfg.MaxConns = cfg.MaxConns
	}

	delay := cfg.RetryDelay
	var lastErr error

	for attempt := 1; attempt <= cfg.MaxRetries; attempt++ {
		pool, dialErr := pgxpool.NewWithConfig(ctx, poolCfg)
		if dialErr != nil {
			lastErr = dialErr
		} else {
			pingCtx, cancel := context.WithTimeout(ctx, cfg.ConnectTimeout)
			pingErr := pool.Ping(pingCtx)
			cancel()
			if pingErr == nil {
				return &Client{pool: pool, url: url}, nil
			}
			lastErr = pingErr
			pool.Close()
		}

		if attempt == cfg.MaxRetries {
			break
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("db: context cancelled while connecting: %w", ctx.Err())
		case <-time.After(delay):
			delay *= 2 // exponential back-off
		}
	}

	return nil, fmt.Errorf("db: failed to connect after %d attempts: %w", cfg.MaxRetries, lastErr)
}

// Pool returns the underlying pgxpool.Pool for use with SQLC-generated code.
func (c *Client) Pool() *pgxpool.Pool { return c.pool }

// Ping verifies the connection is alive. Use for liveness probes.
func (c *Client) Ping(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := c.pool.Ping(ctx); err != nil {
		return fmt.Errorf("db: ping failed: %w", err)
	}
	return nil
}

// HealthCheck returns a descriptive status map suitable for a /healthz endpoint.
func (c *Client) HealthCheck(ctx context.Context) map[string]any {
	stats := c.pool.Stat()
	status := "ok"
	if err := c.Ping(ctx); err != nil {
		status = "degraded: " + err.Error()
	}
	return map[string]any{
		"status":           status,
		"total_conns":      stats.TotalConns(),
		"idle_conns":       stats.IdleConns(),
		"acquired_conns":   stats.AcquiredConns(),
		"max_conns":        stats.MaxConns(),
	}
}

// Close releases all connections in the pool.
func (c *Client) Close() { c.pool.Close() }
