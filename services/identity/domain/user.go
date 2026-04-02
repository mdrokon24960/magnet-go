// Package domain contains the pure business entities and rules for the Identity service.
// Zero external dependencies — safe to test in isolation.
package domain

import (
	"errors"
	"time"
)

// ── Enums ──────────────────────────────────────────────────────────────────

type UserStatus string

const (
	StatusActive   UserStatus = "active"
	StatusInactive UserStatus = "inactive"
	StatusBanned   UserStatus = "banned"
)

// ── Entities ───────────────────────────────────────────────────────────────

type User struct {
	ID           string     `json:"id"`
	Username     string     `json:"username"`
	Email        string     `json:"email"`
	PasswordHash string     `json:"-"`
	Status       UserStatus `json:"status"`
	Roles        []Role     `json:"roles"`
	Permissions  []string   `json:"permissions"` // Flattened slugs for JSON
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

type Role struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Description string       `json:"description"`
	IsSystem    bool         `json:"is_system"`
	Permissions []Permission `json:"permissions"`
}

type Permission struct {
	ID       string `json:"id"`
	Slug     string `json:"slug"` // e.g. "ticket:read:all"
	Resource string `json:"resource"`
}

type RefreshToken struct {
	ID        string
	UserID    string
	TokenHash string
	ExpiresAt time.Time
}

// ── Domain rules ───────────────────────────────────────────────────────────

// HasPermission checks if a user has a given permission slug (union of all roles).
func (u *User) HasPermission(slug string) bool {
	for _, r := range u.Roles {
		for _, p := range r.Permissions {
			if p.Slug == slug {
				return true
			}
		}
	}
	return false
}

// IsActive returns true only for non-deactivated users.
func (u *User) IsActive() bool { return u.Status == StatusActive }

// PermissionSlugs flattens all permission slugs from all roles (deduplicated).
func (u *User) PermissionSlugs() []string {
	seen := make(map[string]struct{})
	out := make([]string, 0)
	for _, r := range u.Roles {
		for _, p := range r.Permissions {
			if _, ok := seen[p.Slug]; !ok {
				seen[p.Slug] = struct{}{}
				out = append(out, p.Slug)
			}
		}
	}
	return out
}

// ── Validation ─────────────────────────────────────────────────────────────

var (
	ErrEmailRequired    = errors.New("email is required")
	ErrPasswordTooShort = errors.New("password must be at least 8 characters")
	ErrUsernameRequired = errors.New("username is required")
	ErrUserInactive     = errors.New("user account is not active")
	ErrRoleIsSystem     = errors.New("cannot delete a system role")
)

func ValidateRegistration(username, email, password string) error {
	if username == "" {
		return ErrUsernameRequired
	}
	if email == "" {
		return ErrEmailRequired
	}
	if len(password) < 8 {
		return ErrPasswordTooShort
	}
	return nil
}
