package config

import (
	"strings"

	"github.com/spf13/viper"
)

// Config is the unified config bag. Each service binds its own subset.
type Config struct {
	DatabaseURL      string `mapstructure:"DATABASE_URL"`
	RabbitMQURL      string `mapstructure:"RABBITMQ_URL"`
	JWTSecret        string `mapstructure:"JWT_SECRET"`
	HTTPPort         string `mapstructure:"HTTP_PORT"`
	GRPCPort         string `mapstructure:"GRPC_PORT"`
	IdentityGRPC     string `mapstructure:"IDENTITY_GRPC"`
	TicketGRPC       string `mapstructure:"TICKET_GRPC"`
	TicketHTTP       string `mapstructure:"TICKET_HTTP"`
	AIGRPC           string `mapstructure:"AI_GRPC"`
	OpenRouterAPIKey string `mapstructure:"OPENROUTER_API_KEY"`
	RedisURL         string `mapstructure:"REDIS_URL"`

	// SMTP / notification
	SMTPHost     string `mapstructure:"SMTP_HOST"`
	SMTPPort     int    `mapstructure:"SMTP_PORT"`
	SMTPUser     string `mapstructure:"SMTP_USER"`
	SMTPPassword string `mapstructure:"SMTP_PASS"`
	SMTPFrom     string `mapstructure:"SMTP_FROM"`
	SMTPTLS      bool   `mapstructure:"SMTP_TLS"`
	AppBaseURL   string `mapstructure:"APP_BASE_URL"`
}

// Load reads configuration with the following priority (highest → lowest):
//  1. Real environment variables (set by Docker Compose / OS)
//  2. .env file (local development convenience — ignored inside containers)
//
// We explicitly BindEnv every key so that real env vars ALWAYS win over
// whatever the .env file says — critical for Docker Compose deployments.
func Load() (*Config, error) {
	v := viper.New()
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))

	// Bind each key individually before AutomaticEnv so Viper registers
	// the uppercase env-var names correctly.
	envKeys := []string{
		"DATABASE_URL", "RABBITMQ_URL", "REDIS_URL",
		"JWT_SECRET",
		"HTTP_PORT", "GRPC_PORT",
		"IDENTITY_GRPC", "TICKET_GRPC", "TICKET_HTTP", "AI_GRPC",
		"OPENROUTER_API_KEY",
		"SMTP_HOST", "SMTP_PORT", "SMTP_USER", "SMTP_PASS",
		"SMTP_FROM", "SMTP_TLS", "APP_BASE_URL",
	}
	for _, key := range envKeys {
		_ = v.BindEnv(key)
	}

	v.AutomaticEnv()

	// .env is optional and only useful for bare-metal local dev.
	// In Docker, the file usually doesn't exist inside the image (excluded
	// by .dockerignore), so ReadInConfig is expected to fail and is ignored.
	// When it IS present, BindEnv + AutomaticEnv already locked in the real
	// env vars above, so the file can only fill in keys not set by the OS.
	v.SetConfigFile(".env")
	v.SetConfigType("env")
	_ = v.ReadInConfig()

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}
