package domain

import (
	"errors"
	"time"
)

type Status string
const (
	StatusNew        Status = "new"
	StatusOpen       Status = "open"
	StatusInProgress Status = "in_progress"
	StatusResolved   Status = "resolved"
	StatusClosed     Status = "closed"
)

type Priority string
const (
	PriorityLow      Priority = "low"
	PriorityMedium   Priority = "medium"
	PriorityHigh     Priority = "high"
	PriorityCritical Priority = "critical"
)

type Visibility string
const (
	VisibilityPublic   Visibility = "public"
	VisibilityInternal Visibility = "internal"
)

// AllowedTransitions enforce the State Machine defined in the SRS.
var AllowedTransitions = map[Status][]Status{
	StatusNew:        {StatusOpen},
	StatusOpen:       {StatusInProgress, StatusClosed},
	StatusInProgress: {StatusResolved, StatusOpen},
	StatusResolved:   {StatusClosed, StatusOpen},
	StatusClosed:     {}, // terminal
}

func CanTransition(from, to Status) bool {
	for _, allowed := range AllowedTransitions[from] {
		if allowed == to {
			return true
		}
	}
	return false
}

type Ticket struct {
	ID           string
	CustomerID   string
	Title        string
	Description  string
	Status       Status
	Category     *string
	Priority     *Priority
	Summary      *string
	Feedback     *string
	AdminPrompt  *string
	AIConfidence *float64
	AIModelUsed  *string
	AssigneeID   *string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

var (
	ErrInvalidStatusTransition = errors.New("invalid status transition")
	ErrTicketNotFound          = errors.New("ticket not found")
	ErrValidation              = errors.New("invalid title or description")
)

func ValidateCreate(title, description string) error {
	if title == "" || description == "" {
		return ErrValidation
	}
	return nil
}
