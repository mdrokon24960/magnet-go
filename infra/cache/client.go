// Package cache provides a typed Redis client for Magnet services.
// It wraps go-redis and exposes purpose-built primitives:
//   - Token blocklist  (used by identity to invalidate JWTs on logout)
//   - Permission cache (avoids repeated DB joins on every authenticated request)
//   - Rate limiter     (sliding-window counter, safe for multi-instance deploys)
package cache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// ErrBlocked is returned when a token has been explicitly revoked.
var ErrBlocked = errors.New("token is blocked")

// Client is the shared Redis wrapper.
type Client struct {
	rdb *redis.Client
}

// New connects to Redis using the provided URL (redis://:password@host:port/db).
func New(url string) (*Client, error) {
	opts, err := redis.ParseURL(url)
	if err != nil {
		return nil, fmt.Errorf("redis parse url: %w", err)
	}
	rdb := redis.NewClient(opts)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := rdb.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("redis ping: %w", err)
	}
	return &Client{rdb: rdb}, nil
}

// Close releases the underlying connection pool.
func (c *Client) Close() error { return c.rdb.Close() }

// ── Token blocklist ───────────────────────────────────────────────────────────

const keyBlocklist = "blocklist:"

// BlockToken records a JWT by its jti claim as revoked until ttl expires.
// After ttl the key is automatically removed by Redis, keeping the set lean.
func (c *Client) BlockToken(ctx context.Context, jti string, ttl time.Duration) error {
	return c.rdb.Set(ctx, keyBlocklist+jti, 1, ttl).Err()
}

// IsTokenBlocked returns true when the jti has been explicitly revoked.
func (c *Client) IsTokenBlocked(ctx context.Context, jti string) (bool, error) {
	n, err := c.rdb.Exists(ctx, keyBlocklist+jti).Result()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// ── Permission cache ──────────────────────────────────────────────────────────

const keyPerms = "perms:"

// CachePermissions stores a user's permission slice in Redis.
// The TTL should be ≤ access-token TTL so they stay in sync.
func (c *Client) CachePermissions(ctx context.Context, userID string, perms []string, ttl time.Duration) error {
	b, err := json.Marshal(perms)
	if err != nil {
		return err
	}
	return c.rdb.Set(ctx, keyPerms+userID, b, ttl).Err()
}

// GetPermissions returns cached perms for a user.
// Returns (nil, nil) on cache miss so callers can fallback to DB.
func (c *Client) GetPermissions(ctx context.Context, userID string) ([]string, error) {
	b, err := c.rdb.Get(ctx, keyPerms+userID).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, nil // cache miss
	}
	if err != nil {
		return nil, err
	}
	var perms []string
	if err := json.Unmarshal(b, &perms); err != nil {
		return nil, err
	}
	return perms, nil
}

// InvalidatePermissions removes the cached permissions for a user.
// Call this after role changes so the next request re-fetches from DB.
func (c *Client) InvalidatePermissions(ctx context.Context, userID string) error {
	return c.rdb.Del(ctx, keyPerms+userID).Err()
}

// ── Rate limiter ──────────────────────────────────────────────────────────────

const keyRateLimit = "rate:"

// RateLimitResult is the outcome of a rate-limit check.
type RateLimitResult struct {
	Allowed   bool
	Remaining int64
	ResetIn   time.Duration
}

// CheckRateLimit implements a fixed-window counter keyed by (action, identity).
// window is the counter TTL; limit is the max allowed hits per window.
// Typical use: CheckRateLimit(ctx, "login", clientIP, 10, time.Minute)
func (c *Client) CheckRateLimit(ctx context.Context, action, identity string, limit int64, window time.Duration) (RateLimitResult, error) {
	key := fmt.Sprintf("%s%s:%s", keyRateLimit, action, identity)

	pipe := c.rdb.TxPipeline()
	incr := pipe.Incr(ctx, key)
	pipe.Expire(ctx, key, window)
	if _, err := pipe.Exec(ctx); err != nil {
		return RateLimitResult{Allowed: true}, err // fail open
	}

	count := incr.Val()
	remaining := limit - count
	if remaining < 0 {
		remaining = 0
	}

	ttl, _ := c.rdb.TTL(ctx, key).Result()

	return RateLimitResult{
		Allowed:   count <= limit,
		Remaining: remaining,
		ResetIn:   ttl,
	}, nil
}

// ── Session / refresh-token fast-path ────────────────────────────────────────

const keyRefresh = "refresh:"

// StoreRefreshToken caches a refresh token hash → userID mapping.
// This allows token validation without hitting Postgres.
func (c *Client) StoreRefreshToken(ctx context.Context, tokenHash, userID string, ttl time.Duration) error {
	return c.rdb.Set(ctx, keyRefresh+tokenHash, userID, ttl).Err()
}

// GetRefreshTokenOwner returns the userID for a refresh token hash.
// Returns ("", nil) on miss.
func (c *Client) GetRefreshTokenOwner(ctx context.Context, tokenHash string) (string, error) {
	val, err := c.rdb.Get(ctx, keyRefresh+tokenHash).Result()
	if errors.Is(err, redis.Nil) {
		return "", nil
	}
	return val, err
}

// DeleteRefreshToken removes a refresh token entry on logout.
func (c *Client) DeleteRefreshToken(ctx context.Context, tokenHash string) error {
	return c.rdb.Del(ctx, keyRefresh+tokenHash).Err()
}

// ── Health ────────────────────────────────────────────────────────────────────

// Ping checks the connection is alive.
func (c *Client) Ping(ctx context.Context) error {
	return c.rdb.Ping(ctx).Err()
}
