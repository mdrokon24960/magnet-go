package app

import (
	"errors"
)

var (
	ErrInvalidCredentials  = errors.New("invalid email or password")
	ErrUserNotFound        = errors.New("user not found")
	ErrDuplicateEmail      = errors.New("email already in use")
	ErrDuplicateUsername   = errors.New("username already in use")
	ErrInvalidToken        = errors.New("invalid or expired token")
	ErrUnauthorized        = errors.New("unauthorized action")
	ErrDuplicateRole       = errors.New("role already exists")
	ErrRoleNotFound        = errors.New("role not found")
)
