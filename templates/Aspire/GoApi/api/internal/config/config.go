// Package config loads the service settings from environment variables.
// Aspire sets these when it runs the service; see the AppHost for the mapping.
package config

import (
	"fmt"
	"time"

	"github.com/caarlos0/env/v11"
)

// Config holds every setting the service reads at startup.
type Config struct {
	// Host is the interface to listen on. Containers set it to 0.0.0.0.
	Host string `env:"HOST" envDefault:"localhost"`
	// Port is the port for the API. Aspire assigns it through PORT.
	Port int `env:"PORT" envDefault:"8080"`
	// HealthPort, when set, serves /health and /alive only on this port
	// so they are not reachable through the public ingress.
	HealthPort int `env:"HEALTH_PORT"`
	// DatabaseURL is a PostgreSQL connection URI.
	DatabaseURL string `env:"DATABASE_URL,required,notEmpty"`
	// MigrateOnStartup makes the API apply pending migrations before it serves requests.
	// The AppHost sets it when publishing to Azure, where no separate step runs them first.
	MigrateOnStartup bool `env:"MIGRATE_ON_STARTUP"`
	// APIReference serves the interactive API reference at /scalar.
	// The AppHost sets it for local runs only, never when publishing.
	APIReference bool `env:"API_REFERENCE"`
	// RateLimitPerMinute is how many requests each client IP can make per minute
	// (all at once, then spread evenly). 0 turns rate limiting off.
	RateLimitPerMinute int `env:"RATE_LIMIT_PER_MINUTE" envDefault:"300"`
	// TrustForwardedFor takes the client IP from the rightmost X-Forwarded-For entry.
	// Set it only behind a proxy that adds that entry, such as Azure Container Apps'
	// ingress; otherwise clients could choose the address they are limited by.
	TrustForwardedFor bool `env:"TRUST_FORWARDED_FOR"`
	// ShutdownTimeout bounds how long in-flight requests get to finish.
	ShutdownTimeout time.Duration `env:"SHUTDOWN_TIMEOUT" envDefault:"10s"`
}

// Load reads the configuration from the environment.
func Load() (Config, error) {
	cfg, err := env.ParseAs[Config]()
	if err != nil {
		return Config{}, fmt.Errorf("load configuration: %w", err)
	}

	return cfg, nil
}
