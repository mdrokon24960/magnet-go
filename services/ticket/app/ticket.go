package app

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/magnet/infra/mq"
	"github.com/rs/zerolog/log"
	"github.com/magnet/ticket/domain"
	"github.com/magnet/ticket/repository"
)

type TicketApp struct {
	repo *repository.Queries
	mq   *mq.Client
}

func NewTicketApp(repo *repository.Queries, mqClient *mq.Client) *TicketApp {
	return &TicketApp{repo: repo, mq: mqClient}
}

func (a *TicketApp) CreateTicket(ctx context.Context, customerID, title, desc, catHint, priority string) (*domain.Ticket, error) {
	if err := domain.ValidateCreate(title, desc); err != nil {
		return nil, err
	}
	cid, err := uuid.Parse(customerID)
	if err != nil {
		return nil, err
	}
	
	row, err := a.repo.CreateTicket(ctx, repository.CreateTicketParams{
		CustomerID:  cid,
		Title:       title,
		Description: desc,
		Category:    pgtype.Text{String: catHint, Valid: catHint != ""},
		Priority:    repository.NullTicketPriority{TicketPriority: repository.TicketPriority(priority), Valid: priority != ""},
	})
	if err != nil {
		return nil, err
	}

	p := domain.Priority(row.Priority.TicketPriority)
	t := &domain.Ticket{
		ID:          row.ID.String(),
		CustomerID:  row.CustomerID.String(),
		Title:       row.Title,
		Description: row.Description,
		Status:      domain.Status(row.Status),
		Category:    &row.Category.String,
		Priority:    &p,
	}

	// Async AI Classification Publish
	_ = a.mq.Publish(ctx, "ticket.created", t)

	return t, nil
}

func (a *TicketApp) UpdateClassification(ctx context.Context, ticketID, category, priority string, conf float64, tags []string, summary, modelSlug string) error {
	tid, err := uuid.Parse(ticketID)
	if err != nil {
		return err
	}
	_, err = a.repo.UpdateTicketClassification(ctx, repository.UpdateTicketClassificationParams{
		ID:           tid,
		Category:     pgtype.Text{String: category, Valid: true},
		Priority:     repository.NullTicketPriority{TicketPriority: repository.TicketPriority(priority), Valid: true},
		AiConfidence: pgtype.Float8{Float64: conf, Valid: true},
		AiModelUsed:  pgtype.Text{String: modelSlug, Valid: true},
		AiSummary:    pgtype.Text{String: summary, Valid: true},
	})
	// Log audit ...
	return err
}
func (a *TicketApp) GetStats(ctx context.Context) (repository.GetTicketStatsRow, error) {
	return a.repo.GetTicketStats(ctx)
}

func (a *TicketApp) ListTickets(ctx context.Context, page, pageSize int, status, customerID string) ([]domain.Ticket, int, error) {
	cid := pgtype.UUID{}
	if customerID != "" {
		parsed, err := uuid.Parse(customerID)
		if err == nil {
			cid = pgtype.UUID{Bytes: parsed, Valid: true}
		}
	}

	rows, err := a.repo.ListTickets(ctx, repository.ListTicketsParams{
		Limit:      int32(pageSize),
		Offset:     int32((page - 1) * pageSize),
		Status:     repository.NullTicketStatus{TicketStatus: repository.TicketStatus(status), Valid: status != ""},
		CustomerID: cid,
	})
	if err != nil {
		return nil, 0, err
	}
	tickets := make([]domain.Ticket, len(rows))
	for i, r := range rows {
		t := domain.Ticket{
			ID:          r.ID.String(),
			CustomerID:  r.CustomerID.String(),
			Title:       r.Title,
			Status:      domain.Status(r.Status),
			Description: r.Description,
			CreatedAt:   r.CreatedAt.Time,
		}
		if r.Category.Valid {
			c := r.Category.String
			t.Category = &c
		}
		if r.Priority.Valid {
			p := domain.Priority(r.Priority.TicketPriority)
			t.Priority = &p
		}
		if r.AiSummary.Valid {
			s := r.AiSummary.String
			t.Summary = &s
		}
		if r.AiFeedback.Valid {
			f := r.AiFeedback.String
			t.Feedback = &f
		}
		if r.LatestAdminPrompt.Valid {
			ap := r.LatestAdminPrompt.String
			t.AdminPrompt = &ap
		}
		tickets[i] = t
	}
	return tickets, len(tickets), nil
}

func (a *TicketApp) UpdateFeedback(ctx context.Context, ticketID, feedback string) error {
	tid, err := uuid.Parse(ticketID)
	if err != nil {
		return err
	}
	_, err = a.repo.UpdateTicketFeedback(ctx, repository.UpdateTicketFeedbackParams{
		ID:         tid,
		AiFeedback: pgtype.Text{String: feedback, Valid: true},
	})
	return err
}

func (a *TicketApp) UpdateStatus(ctx context.Context, ticketID, status, prompt string) error {
	tid, err := uuid.Parse(ticketID)
	if err != nil {
		return err
	}
	t, err := a.repo.UpdateTicketStatus(ctx, repository.UpdateTicketStatusParams{
		ID:                 tid,
		Status:             repository.TicketStatus(status),
		LatestAdminPrompt: pgtype.Text{String: prompt, Valid: prompt != ""},
	})
	if err != nil {
		return err
	}

	// Trigger AI generation of feedback/email
	err = a.mq.Publish(ctx, "ticket.status_changed", map[string]any{
		"ticket_id":    t.ID.String(),
		"status":       string(t.Status),
		"admin_prompt": prompt,
	})
	if err != nil {
		return err
	}
	log.Debug().
		Str("ticket_id", t.ID.String()).
		Str("prompt", prompt).
		Msg("published ticket status changed event")

	return nil
}

func (a *TicketApp) GetTicket(ctx context.Context, ticketID string) (*domain.Ticket, error) {
	tid, err := uuid.Parse(ticketID)
	if err != nil {
		return nil, err
	}
	r, err := a.repo.GetTicketByID(ctx, tid)
	if err != nil {
		return nil, err
	}
	t := &domain.Ticket{
		ID:          r.ID.String(),
		CustomerID:  r.CustomerID.String(),
		Title:       r.Title,
		Description: r.Description,
		Status:      domain.Status(r.Status),
		CreatedAt:   r.CreatedAt.Time,
	}
	if r.Category.Valid {
		c := r.Category.String
		t.Category = &c
	}
	if r.Priority.Valid {
		p := domain.Priority(r.Priority.TicketPriority)
		t.Priority = &p
	}
	if r.AiSummary.Valid {
		s := r.AiSummary.String
		t.Summary = &s
	}
	if r.AiFeedback.Valid {
		f := r.AiFeedback.String
		t.Feedback = &f
	}
	if r.LatestAdminPrompt.Valid {
		ap := r.LatestAdminPrompt.String
		t.AdminPrompt = &ap
	}
	return t, nil
}
