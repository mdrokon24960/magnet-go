// Package handler contains the RabbitMQ event handlers for the notification service.
package handler

import (
	"encoding/json"
	"fmt"

	"github.com/magnet/notification/mailer"
	"github.com/magnet/notification/templates"
	"github.com/rs/zerolog"
)

const appName = "Magnet"

// NotificationHandler dispatches email notifications based on domain events.
type NotificationHandler struct {
	mailer     *mailer.Mailer
	appBaseURL string
	log        zerolog.Logger
}

// New creates a NotificationHandler.
func New(m *mailer.Mailer, appBaseURL string, log zerolog.Logger) *NotificationHandler {
	return &NotificationHandler{mailer: m, appBaseURL: appBaseURL, log: log}
}

// HandleUserRegistered sends a welcome email when a new user registers.
func (h *NotificationHandler) HandleUserRegistered(body []byte) error {
	var evt struct {
		UserID   string `json:"user_id"`
		Username string `json:"username"`
		Email    string `json:"email"`
	}
	if err := json.Unmarshal(body, &evt); err != nil {
		return fmt.Errorf("unmarshal user.registered: %w", err)
	}

	html, err := mailer.RenderTemplate(templates.Welcome, templates.WelcomeData{
		Username:   evt.Username,
		Email:      evt.Email,
		AppName:    appName,
		AppBaseURL: h.appBaseURL,
	})
	if err != nil {
		return fmt.Errorf("render welcome template: %w", err)
	}

	if err := h.mailer.Send(mailer.Message{
		To:       evt.Email,
		Subject:  fmt.Sprintf("Welcome to %s, %s! 🎉", appName, evt.Username),
		HTMLBody: html,
	}); err != nil {
		return fmt.Errorf("send welcome email to %s: %w", evt.Email, err)
	}

	h.log.Info().Str("event", "user.registered").Str("email", evt.Email).Msg("welcome email sent")
	return nil
}

// HandleUserLogin sends a login-alert email after a successful sign-in.
func (h *NotificationHandler) HandleUserLogin(body []byte) error {
	var evt struct {
		UserID    string `json:"user_id"`
		Email     string `json:"email"`
		Username  string `json:"username"`
		LoginTime string `json:"login_time"`
	}
	if err := json.Unmarshal(body, &evt); err != nil {
		return fmt.Errorf("unmarshal user.login: %w", err)
	}

	html, err := mailer.RenderTemplate(templates.LoginAlert, templates.LoginAlertData{
		Username:  evt.Username,
		Email:     evt.Email,
		LoginTime: evt.LoginTime,
		AppName:   appName,
	})
	if err != nil {
		return fmt.Errorf("render login template: %w", err)
	}

	if err := h.mailer.Send(mailer.Message{
		To:       evt.Email,
		Subject:  fmt.Sprintf("[%s] New login to your account", appName),
		HTMLBody: html,
	}); err != nil {
		return fmt.Errorf("send login alert to %s: %w", evt.Email, err)
	}

	h.log.Info().Str("event", "user.login").Str("email", evt.Email).Msg("login alert email sent")
	return nil
}

// HandleRoleAssigned sends an email when a user is granted a new role.
func (h *NotificationHandler) HandleRoleAssigned(body []byte) error {
	var evt struct {
		ActorID string `json:"actor_id"`
		UserID  string `json:"user_id"`
		Role    string `json:"role"`
	}
	if err := json.Unmarshal(body, &evt); err != nil {
		return fmt.Errorf("unmarshal user.role_assigned: %w", err)
	}

	h.log.Info().
		Str("event", "user.role_assigned").
		Str("user_id", evt.UserID).
		Str("role", evt.Role).
		Msg("role assigned (email logged)")

	return nil
}

// HandleTicketStatusUpdate sends an email when a ticket status changes and AI feedback is generated.
func (h *NotificationHandler) HandleTicketStatusUpdate(body []byte) error {
	var evt struct {
		Email      string `json:"email"`
		Username   string `json:"username"`
		TicketID   string `json:"ticket_id"`
		Title      string `json:"title"`
		Status     string `json:"status"`
		AiFeedback string `json:"ai_feedback"`
	}
	if err := json.Unmarshal(body, &evt); err != nil {
		return fmt.Errorf("unmarshal ticket.updated: %w", err)
	}

	html, err := mailer.RenderTemplate(templates.TicketUpdate, templates.TicketUpdateData{
		Username:   evt.Username,
		TicketID:   evt.TicketID,
		Title:      evt.Title,
		Status:     evt.Status,
		Feedback:   evt.AiFeedback,
		AppBaseURL: h.appBaseURL,
	})
	if err != nil {
		return fmt.Errorf("render ticket update template: %w", err)
	}

	if err := h.mailer.Send(mailer.Message{
		To:      evt.Email,
		Subject: fmt.Sprintf("[%s] Ticket Update: %s (Status: %s)", appName, evt.Title, evt.Status),
		HTMLBody: html,
	}); err != nil {
		return fmt.Errorf("send ticket update email: %w", err)
	}

	h.log.Info().Str("event", "ticket.updated").Str("email", evt.Email).Msg("ticket update email sent")
	return nil
}
