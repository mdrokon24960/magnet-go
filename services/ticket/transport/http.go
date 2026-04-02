package transport

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
	jwt "github.com/golang-jwt/jwt/v5"
	"github.com/magnet/ticket/app"
)

type HTTPServer struct {
	ticketApp *app.TicketApp
	secret    string
}

func NewHTTPServer(app *app.TicketApp, secret string) *HTTPServer {
	return &HTTPServer{ticketApp: app, secret: secret}
}

func (s *HTTPServer) SetupRoutes() http.Handler {
	r := chi.NewRouter()
	r.Use(chimiddleware.Recoverer)

	// Internal-only route — no JWT, only reachable from Docker-internal network (admin-gateway)
	r.Get("/internal/tickets", s.handleListAllTickets)

	// Customer-facing routes (require JWT)
	r.Group(func(r chi.Router) {
		r.Use(s.jwtMiddleware)
		r.Get("/api/v1/tickets", s.handleListMyTickets)
		r.Post("/api/v1/tickets", s.handleCreateTicket)
		r.Get("/api/v1/tickets/{id}", s.handleGetTicket)
	})

	return r
}

func (s *HTTPServer) jwtMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if auth == "" || !strings.HasPrefix(auth, "Bearer ") {
			writeErr(w, http.StatusUnauthorized, "missing token")
			return
		}
		raw := strings.TrimPrefix(auth, "Bearer ")
		token, err := jwt.Parse(raw, func(t *jwt.Token) (any, error) {
			return []byte(s.secret), nil
		})
		if err != nil || !token.Valid {
			writeErr(w, http.StatusUnauthorized, "invalid token")
			return
		}
		claims, ok := token.Claims.(jwt.MapClaims)
		if !ok {
			writeErr(w, http.StatusUnauthorized, "invalid claims")
			return
		}
		userID, _ := claims["uid"].(string)
		r.Header.Set("X-User-ID", userID)
		next.ServeHTTP(w, r)
	})
}

func (s *HTTPServer) handleListMyTickets(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	// Database now handles the filtering securely
	tickets, _, err := s.ticketApp.ListTickets(r.Context(), 1, 100, "", userID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "failed to fetch tickets")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"tickets": tickets})
}

// handleListAllTickets is an internal-only handler used by admin-gateway.
// It returns ALL tickets with all fields (ai_feedback, latest_admin_prompt, etc.)
// without any user-based filtering. Only reachable from the Docker-internal network.
func (s *HTTPServer) handleListAllTickets(w http.ResponseWriter, r *http.Request) {
	tickets, _, err := s.ticketApp.ListTickets(r.Context(), 1, 200, "", "")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "failed to fetch tickets")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"tickets": tickets})
}

func (s *HTTPServer) handleCreateTicket(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	var req struct {
		CustomerID  string `json:"customer_id"`
		Title       string `json:"title"`
		Description string `json:"description"`
		Category    string `json:"category"`
		Priority    string `json:"priority"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request body")
		return
	}
	// Always use the authenticated user's ID
	req.CustomerID = userID
	t, err := s.ticketApp.CreateTicket(r.Context(), req.CustomerID, req.Title, req.Description, req.Category, req.Priority)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "failed to create ticket: "+err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(t)
}

func (s *HTTPServer) handleGetTicket(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	ticket, err := s.ticketApp.GetTicket(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "ticket not found")
		return
	}
	userID := r.Header.Get("X-User-ID")
	if ticket.CustomerID != userID {
		writeErr(w, http.StatusForbidden, "access denied")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(ticket)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
