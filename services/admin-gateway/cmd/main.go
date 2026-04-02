package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/magnet/infra/config"
	"github.com/magnet/infra/logger"
	"github.com/magnet/infra/middleware"
	"github.com/magnet/infra/mq"
	pb "github.com/magnet/infra/proto"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type Router struct {
	identity   pb.IdentityServiceClient
	ticket     pb.TicketServiceClient
	mq         *mq.Client
	ticketHTTP string // base URL of ticket service HTTP API, e.g. http://ticket:8082
}

func (router *Router) Setup(secret string) http.Handler {
	r := chi.NewRouter()
	r.Use(chimiddleware.Logger)
	r.Use(chimiddleware.Recoverer)

	// All admin routes require a valid JWT
	r.Use(middleware.JWT(secret))

	// Admin routes
	r.With(middleware.Require("dashboard:read")).Get("/api/v1/admin/dashboard", router.handleDashboard)
	r.With(middleware.Require("user:read:all")).Get("/api/v1/users", router.handleListUsers)
	r.With(middleware.Require("role:read")).Get("/api/v1/roles", router.handleListRoles)
	r.With(middleware.Require("permission:read")).Get("/api/v1/permissions", router.handleListPermissions)

	// User CRUD
	r.With(middleware.Require("user:update:any")).Post("/api/v1/users", router.handleProvisionUser)
	r.With(middleware.Require("user:delete")).Delete("/api/v1/users/{id}", router.handleDeleteUser)
	r.With(middleware.Require("user:update:any")).Patch("/api/v1/users/{id}/status", router.handleUpdateUserStatus)
	r.With(middleware.Require("user:role:assign")).Post("/api/v1/users/{id}/roles", router.handleAssignRole)
	r.With(middleware.Require("user:role:assign")).Delete("/api/v1/users/{id}/roles", router.handleRevokeRole)

	// Role CRUD
	r.With(middleware.Require("role:create")).Post("/api/v1/roles", router.handleCreateRole)
	r.With(middleware.Require("role:update")).Put("/api/v1/roles/{id}", router.handleUpdateRole)
	r.With(middleware.Require("role:delete")).Delete("/api/v1/roles/{id}", router.handleDeleteRole)

	// Ticket management — admin-only
	r.With(middleware.Require("ticket:read:all")).Get("/api/v1/admin/tickets", router.handleListTickets)
	r.With(middleware.Require("ticket:create")).Post("/api/v1/admin/tickets", router.handleCreateTicket)
	r.With(middleware.Require("ticket:read:all")).Get("/api/v1/tickets", router.handleListTickets)
	r.With(middleware.Require("ticket:create")).Post("/api/v1/tickets", router.handleCreateTicket)
	r.With(middleware.Require("ticket:update:any")).Patch("/api/v1/tickets/{id}/status", router.handleUpdateTicketStatus)
	r.With(middleware.Require("ticket:update:any")).Post("/api/v1/tickets/{id}/send-email", router.handleSendTicketEmail)

	return r
}

func (router *Router) handleListPermissions(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	res, err := router.identity.ListPermissions(r.Context(), &pb.ListPermissionsRequest{})
	if err != nil {
		http.Error(w, `{"error":"failed to fetch permissions"}`, http.StatusInternalServerError)
		return
	}
	json.NewEncoder(w).Encode(map[string]any{"permissions": res.Permissions})
}

func (router *Router) handleListUsers(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	res, err := router.identity.ListUsers(r.Context(), &pb.ListUsersRequest{Page: 1, PageSize: 100})
	if err != nil {
		http.Error(w, `{"error":"failed to fetch users"}`, http.StatusInternalServerError)
		return
	}
	json.NewEncoder(w).Encode(map[string]any{"users": res.Users})
}

func (router *Router) handleListRoles(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	res, err := router.identity.ListRoles(r.Context(), &pb.ListRolesRequest{})
	if err != nil {
		http.Error(w, `{"error":"failed to fetch roles"}`, http.StatusInternalServerError)
		return
	}
	json.NewEncoder(w).Encode(map[string]any{"roles": res.Roles})
}

func (router *Router) handleProvisionUser(w http.ResponseWriter, r *http.Request) {
	var req pb.ProvisionUserRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request body"}`, http.StatusBadRequest)
		return
	}
	res, err := router.identity.ProvisionUser(r.Context(), &req)
	if err != nil {
		http.Error(w, `{"error":"` + err.Error() + `"}`, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(res)
}

func (router *Router) handleDeleteUser(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	_, err := router.identity.DeleteUser(r.Context(), &pb.DeleteUserRequest{UserId: id})
	if err != nil {
		http.Error(w, `{"error":"failed to delete user"}`, http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (router *Router) handleUpdateUserStatus(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req struct { Status string `json:"status"` }
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request body"}`, http.StatusBadRequest)
		return
	}
	_, err := router.identity.UpdateUserStatus(r.Context(), &pb.UpdateUserStatusRequest{
		UserId: id,
		Status: req.Status,
	})
	if err != nil {
		http.Error(w, `{"error":"failed to update status"}`, http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (router *Router) handleAssignRole(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req struct { Role string `json:"role"` }
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid body"}`, http.StatusBadRequest)
		return
	}
	_, err := router.identity.UpdateUserRole(r.Context(), &pb.UpdateUserRoleRequest{
		UserId:   id,
		RoleName: req.Role,
		Revoke:   false,
	})
	if err != nil {
		http.Error(w, `{"error":"failed to assign role"}`, http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (router *Router) handleRevokeRole(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req struct { Role string `json:"role"` }
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid body"}`, http.StatusBadRequest)
		return
	}
	_, err := router.identity.UpdateUserRole(r.Context(), &pb.UpdateUserRoleRequest{
		UserId:   id,
		RoleName: req.Role,
		Revoke:   true,
	})
	if err != nil {
		http.Error(w, `{"error":"failed to revoke role"}`, http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (router *Router) handleCreateRole(w http.ResponseWriter, r *http.Request) {
	var req pb.CreateRoleRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid body"}`, http.StatusBadRequest)
		return
	}
	res, err := router.identity.CreateRole(r.Context(), &req)
	if err != nil {
		http.Error(w, `{"error":"failed to create role"}`, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(res)
}

func (router *Router) handleUpdateRole(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req pb.UpdateRoleRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid body"}`, http.StatusBadRequest)
		return
	}
	req.RoleId = id
	res, err := router.identity.UpdateRole(r.Context(), &req)
	if err != nil {
		http.Error(w, `{"error":"failed to update role"}`, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(res)
}

func (router *Router) handleDeleteRole(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	_, err := router.identity.DeleteRole(r.Context(), &pb.DeleteRoleRequest{RoleId: id})
	if err != nil {
		http.Error(w, `{"error":"failed to delete role"}`, http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (router *Router) handleListTickets(w http.ResponseWriter, r *http.Request) {
	// Call the ticket service's internal endpoint (Docker-internal network only).
	// This returns the full domain.Ticket struct including ai_feedback and latest_admin_prompt.
	url := router.ticketHTTP + "/internal/tickets"
	resp, err := http.Get(url) //nolint:gosec // internal Docker network only
	if err != nil {
		http.Error(w, `{"error":"failed to reach ticket service"}`, http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(resp.StatusCode)
	var buf [32768]byte
	for {
		n, readErr := resp.Body.Read(buf[:])
		if n > 0 {
			w.Write(buf[:n])
		}
		if readErr != nil {
			break
		}
	}
}

func (router *Router) handleCreateTicket(w http.ResponseWriter, r *http.Request) {
	var req pb.CreateTicketRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid body"}`, http.StatusBadRequest)
		return
	}
	res, err := router.ticket.CreateTicket(r.Context(), &req)
	if err != nil {
		http.Error(w, `{"error":"failed to create ticket"}`, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(res)
}

func (router *Router) handleUpdateTicketStatus(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req struct { 
		Status      string `json:"status"` 
		AdminPrompt string `json:"admin_prompt"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid body"}`, http.StatusBadRequest)
		return
	}
	res, err := router.ticket.UpdateTicketStatus(r.Context(), &pb.UpdateStatusRequest{
		TicketId:    id,
		Status:      req.Status,
		AdminPrompt: req.AdminPrompt,
	})
	if err != nil {
		http.Error(w, `{"error":"failed to update ticket status"}`, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(res)
}

func (router *Router) handleDashboard(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	stats, err := router.ticket.GetDashboardStats(r.Context(), &pb.DashboardStatsRequest{})
	if err != nil {
		http.Error(w, `{"error":"failed to fetch stats"}`, http.StatusInternalServerError)
		return
	}

	json.NewEncoder(w).Encode(map[string]any{
		"kpi": map[string]any{
			"total_tickets": stats.TotalTickets,
			"open_tickets":  stats.OpenTickets,
			"avg_res_time":  "Live",
		},
	})
}

// handleSendTicketEmail is called by the admin to actually dispatch the AI-generated email.
// The frontend passes: { feedback, title, status } in the request body.
func (router *Router) handleSendTicketEmail(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req struct {
		Feedback string `json:"feedback"`
		Title    string `json:"title"`
		Status   string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request body"}`, http.StatusBadRequest)
		return
	}
	if req.Feedback == "" {
		http.Error(w, `{"error":"feedback is required"}`, http.StatusBadRequest)
		return
	}

	// Get ticket to find customer_id
	ticket, err := router.ticket.GetTicketByID(r.Context(), &pb.GetTicketRequest{TicketId: id})
	if err != nil {
		http.Error(w, `{"error":"ticket not found"}`, http.StatusNotFound)
		return
	}

	// Resolve customer email from identity service
	user, err := router.identity.GetUserByID(r.Context(), &pb.GetUserByIDRequest{UserId: ticket.CustomerId})
	if err != nil {
		http.Error(w, `{"error":"could not resolve customer email"}`, http.StatusInternalServerError)
		return
	}

	// Publish notification event → mailer picks it up
	if err := router.mq.PublishToExchange(r.Context(), mq.ExchangeIdentity, "notification.ticket_updated", map[string]any{
		"email":       user.Email,
		"username":    user.Username,
		"ticket_id":   id,
		"title":       req.Title,
		"status":      req.Status,
		"ai_feedback": req.Feedback,
	}); err != nil {
		http.Error(w, `{"error":"failed to queue email"}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"success": true, "email": user.Email})
}

func main() {
	log := logger.New("admin-gateway")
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

	// ── Downstream gRPC connections ───────────────────────────────────────────
	idConn, err := grpc.NewClient(cfg.IdentityGRPC, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatal().Err(err).Str("addr", cfg.IdentityGRPC).Msg("identity grpc: dial failed")
	}
	defer idConn.Close()
	log.Info().Str("addr", cfg.IdentityGRPC).Msg("identity grpc: connected")

	tkConn, err := grpc.NewClient(cfg.TicketGRPC, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatal().Err(err).Str("addr", cfg.TicketGRPC).Msg("ticket grpc: dial failed")
	}
	defer tkConn.Close()
	log.Info().Str("addr", cfg.TicketGRPC).Msg("ticket grpc: connected")

	// ── HTTP server ───────────────────────────────────────────────────────────
	ticketHTTP := cfg.TicketHTTP
	if ticketHTTP == "" {
		ticketHTTP = "http://ticket:8082" // safe default for Docker Compose
	}
	router := &Router{
		identity:   pb.NewIdentityServiceClient(idConn),
		ticket:     pb.NewTicketServiceClient(tkConn),
		mq:         mqClient,
		ticketHTTP: ticketHTTP,
	}
	server := &http.Server{
		Addr:    ":" + cfg.HTTPPort,
		Handler: router.Setup(cfg.JWTSecret),
	}

	go func() {
		log.Info().Str("port", cfg.HTTPPort).Msg("http: listening")
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal().Err(err).Msg("http: server error")
		}
	}()

	<-ctx.Done()
	log.Info().Msg("shutting down gracefully…")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Error().Err(err).Msg("http: shutdown error")
	}
	log.Info().Msg("shutdown complete")
}
