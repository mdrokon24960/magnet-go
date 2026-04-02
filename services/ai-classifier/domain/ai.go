package domain

import (
	"errors"
	"strings"
)

type AIModel struct {
	ID          string `json:"id"`
	Slug        string `json:"slug"`
	DisplayName string `json:"display_name"`
	IsActive    bool   `json:"is_active"`
	IsFree      bool   `json:"is_free"`
}

var ErrModelNotFree = errors.New("model must be an openrouter free-tier model (ends with :free)")

func ValidateModelSlug(slug string) error {
	if !strings.HasSuffix(slug, ":free") {
		return ErrModelNotFree
	}
	return nil
}

type ClassificationResult struct {
	Category   string   `json:"category"`
	Priority   string   `json:"priority"`
	Confidence float64  `json:"confidence"`
	Tags       []string `json:"tags"`
	Summary    string   `json:"summary"`
}

// ModelRegistry allows swapping models dynamically
type ModelRegistry interface {
	GetActiveModel() (string, error)
	GetModelSlug(id string) (string, error)
	ListModels() ([]AIModel, error)
	SetActive(id string) error
	RecordMetrics(slug string, success bool, latencyMs float64)
}
