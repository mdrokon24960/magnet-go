package transport

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	jwt "github.com/golang-jwt/jwt/v5"
	"github.com/magnet/identity/app"
	"github.com/magnet/infra/cache"
	"github.com/magnet/infra/middleware"
)

// HTTPServer wires the HTTP layer for the identity service.
type HTTPServer struct {
	authApp *app.AuthApp
	rbacApp *app.RBACApp
	secret  string
	bl      middleware.TokenBlocklist // Redis blocklist (nil = no check)
	rc      *cache.Client            // Redis client for rate limiting (nil = disabled)
}

// NewHTTPServer constructs an HTTPServer.
// bl and rc may both be nil – the server degrades gracefully.
func NewHTTPServer(authApp *app.AuthApp, rbacApp *app.RBACApp, secret string, bl middleware.TokenBlocklist, rc *cache.Client) *HTTPServer {
	return &HTTPServer{
		authApp: authApp,
		rbacApp: rbacApp,
		secret:  secret,
		bl:      bl,
		rc:      rc,
	}
}

func (s *HTTPServer) SetupRoutes() http.Handler {
	r := chi.NewRouter()

	// Public – rate-limited
	r.With(s.rateLimit("login", 10, time.Minute)).Post("/api/v1/auth/login", s.handleLogin)
	r.With(s.rateLimit("register", 5, time.Minute)).Post("/api/v1/auth/register", s.handleRegister)

	// Protected routes (JWT + optional blocklist check)
	r.Group(func(r chi.Router) {
		r.Use(middleware.JWTWithBlocklist(s.secret, s.bl))
		r.With(middleware.Require("ticket:read:own")).Get("/api/v1/users/me", s.handleGetMe)
		r.Post("/api/v1/auth/logout", s.handleLogout)
	})

	return r
}

// rateLimit returns a per-IP fixed-window rate-limit middleware.
func (s *HTTPServer) rateLimit(action string, limit int64, window time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if s.rc == nil {
				next.ServeHTTP(w, r)
				return
			}
			ip := middleware.ClientIP(r)
			result, err := s.rc.CheckRateLimit(r.Context(), action, ip, limit, window)
			if err != nil {
				// Fail-open: Redis outage should NOT block legitimate users
				next.ServeHTTP(w, r)
				return
			}
			w.Header().Set("X-RateLimit-Remaining", itoa(result.Remaining))
			if !result.Allowed {
				w.Header().Set("Retry-After", itoa(int64(result.ResetIn.Seconds())))
				writeErr(w, http.StatusTooManyRequests, "rate limit exceeded")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func (s *HTTPServer) handleRegister(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request body")
		return
	}
	u, err := s.authApp.Register(r.Context(), req.Username, req.Email, req.Password)
	if err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(u)
}

func (s *HTTPServer) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request body")
		return
	}
	tokens, err := s.authApp.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "invalid credentials")
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "refresh_token",
		Value:    tokens.RefreshToken,
		Path:     "/",
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
	})

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"access_token": tokens.AccessToken})
}

func (s *HTTPServer) handleLogout(w http.ResponseWriter, r *http.Request) {
	raw := r.Header.Get("Authorization")
	if len(raw) > 7 {
		raw = raw[7:] // strip "Bearer "
	}

	// Decode without sig verify (already done by JWTWithBlocklist middleware)
	parser := jwt.NewParser()
	tok, _, err := parser.ParseUnverified(raw, jwt.MapClaims{})
	if err == nil {
		if mc, ok := tok.Claims.(jwt.MapClaims); ok {
			jti, _ := mc["jti"].(string)
			exp, _ := mc["exp"].(float64)
			remaining := time.Until(time.Unix(int64(exp), 0))
			if jti != "" && remaining > 0 {
				_ = s.authApp.Logout(r.Context(), jti, remaining)
			}
		}
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "refresh_token",
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		MaxAge:   -1,
	})

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"message": "logged out"})
}

func (s *HTTPServer) handleGetMe(w http.ResponseWriter, r *http.Request) {
	uid := middleware.UserID(r.Context())
	u, err := s.rbacApp.GetUser(r.Context(), uid)
	if err != nil {
		writeErr(w, http.StatusNotFound, "user not found")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(u)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	buf := make([]byte, 0, 20)
	for n > 0 {
		buf = append([]byte{byte('0' + n%10)}, buf...)
		n /= 10
	}
	return string(buf)
}
