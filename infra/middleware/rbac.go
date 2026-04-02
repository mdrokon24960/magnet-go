// Package middleware provides reusable HTTP middleware for all Magnet services.
package middleware

import (
	"context"
	"net/http"
	"os"
	"strings"

	"github.com/golang-jwt/jwt/v5"
)

type contextKey string

const (
	CtxUserID      contextKey = "user_id"
	CtxPermissions contextKey = "permissions"
)

// Claims is the JWT payload structure.
type Claims struct {
	UserID      string   `json:"uid"`
	Email       string   `json:"email"`
	Roles       []string `json:"roles"`
	Permissions []string `json:"permissions"` // Support both standard and tagged
	jwt.RegisteredClaims
}

// TokenBlocklist is satisfied by *cache.Client – kept as interface to avoid
// a circular import between infra/middleware and infra/cache.
type TokenBlocklist interface {
	IsTokenBlocked(ctx context.Context, jti string) (bool, error)
}

// JWT validates the Bearer token and injects claims into context.
func JWT(secret string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
			if raw == "" {
				http.Error(w, `{"error":"missing token"}`, http.StatusUnauthorized)
				return
			}
			claims := &Claims{}
			if _, err := jwt.ParseWithClaims(raw, claims, func(*jwt.Token) (any, error) {
				return []byte(secret), nil
			}); err != nil {
				http.Error(w, `{"error":"invalid token: `+err.Error()+`"}`, http.StatusUnauthorized)
				return
			}
			ctx := context.WithValue(r.Context(), CtxUserID, claims.UserID)
			ctx = context.WithValue(ctx, CtxPermissions, claims.Permissions)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// JWTWithBlocklist extends JWT by also checking a token-blocklist (Redis).
// If the jti is found in the blocklist the request is rejected with 401.
// When bl is nil it behaves identically to JWT (fail-open).
func JWTWithBlocklist(secret string, bl TokenBlocklist) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
			if raw == "" {
				http.Error(w, `{"error":"missing token"}`, http.StatusUnauthorized)
				return
			}
			claims := &Claims{}
			if _, err := jwt.ParseWithClaims(raw, claims, func(*jwt.Token) (any, error) {
				return []byte(secret), nil
			}); err != nil {
				http.Error(w, `{"error":"invalid token: `+err.Error()+`"}`, http.StatusUnauthorized)
				return
			}

			// Blocklist check (Redis)
			if bl != nil && claims.ID != "" {
				blocked, err := bl.IsTokenBlocked(r.Context(), claims.ID)
				if err == nil && blocked {
					http.Error(w, `{"error":"token revoked"}`, http.StatusUnauthorized)
					return
				}
			}

			ctx := context.WithValue(r.Context(), CtxUserID, claims.UserID)
			ctx = context.WithValue(ctx, CtxPermissions, claims.Permissions)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RateLimit returns a middleware that enforces a per-IP fixed-window rate limit.
// checker must implement CheckRateLimit; if nil the middleware is a no-op.
type RateLimitChecker interface {
	CheckRateLimit(ctx context.Context, action, identity string, limit int64, window interface{ Nanoseconds() int64 }) (interface{ GetAllowed() bool }, error)
}

// Require enforces that the caller has the given permission.
func Require(perm string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			perms, _ := r.Context().Value(CtxPermissions).([]string)
			for _, p := range perms {
				if p == perm {
					next.ServeHTTP(w, r)
					return
				}
			}
			// Debug trace
			userID := UserID(r.Context())
			os.Stderr.WriteString("RBAC: Denied " + perm + " for user " + userID + ". Has: [" + strings.Join(perms, ",") + "]\n")
			http.Error(w, `{"error":"forbidden: missing `+perm+` permission"}`, http.StatusForbidden)
		})
	}
}

// UserID extracts user_id from context (guaranteed non-empty after JWT middleware).
func UserID(ctx context.Context) string {
	id, _ := ctx.Value(CtxUserID).(string)
	return id
}

// ClientIP extracts the real client IP, honouring X-Forwarded-For.
func ClientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.SplitN(xff, ",", 2)
		return strings.TrimSpace(parts[0])
	}
	ip := r.RemoteAddr
	if colon := strings.LastIndex(ip, ":"); colon != -1 {
		return ip[:colon]
	}
	return ip
}
