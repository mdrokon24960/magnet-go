package logger

import (
	"os"
	"time"

	"github.com/rs/zerolog"
)

// New returns a structured JSON logger with service label and correlation-ID support.
func New(service string) zerolog.Logger {
	return zerolog.New(os.Stdout).
		With().
		Timestamp().
		Str("service", service).
		Logger().
		Level(zerolog.InfoLevel)
}

// WithRequest decorates a logger with HTTP request metadata.
func WithRequest(l zerolog.Logger, method, path, reqID string) zerolog.Logger {
	return l.With().
		Str("method", method).
		Str("path", path).
		Str("req_id", reqID).
		Logger()
}

// Elapsed logs duration since start at Info level.
func Elapsed(l zerolog.Logger, label string, start time.Time) {
	l.Info().Dur("elapsed_ms", time.Since(start)).Msg(label)
}
