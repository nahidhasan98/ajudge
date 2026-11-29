// Package config loads application settings from environment variables.
package config

import (
	"fmt"
	"log/slog"
	"time"

	"github.com/caarlos0/env/v11"
)

// Config holds every setting the application needs. Values come from the
// environment (a .env file is loaded first in development).
type Config struct {
	HTTP    HTTP
	Log     Log
	VJudge  Account `envPrefix:"VJUDGE_"`
	Toph    Account `envPrefix:"TOPH_"`
	Scraper Scraper
}

// HTTP configures the API server.
type HTTP struct {
	Addr            string        `env:"HTTP_ADDR" envDefault:":8080"`
	ReadTimeout     time.Duration `env:"HTTP_READ_TIMEOUT" envDefault:"15s"`
	WriteTimeout    time.Duration `env:"HTTP_WRITE_TIMEOUT" envDefault:"60s"`
	ShutdownTimeout time.Duration `env:"HTTP_SHUTDOWN_TIMEOUT" envDefault:"20s"`
}

// Log configures structured logging.
type Log struct {
	Level  slog.Level `env:"LOG_LEVEL" envDefault:"info"`
	Format string     `env:"LOG_FORMAT" envDefault:"text"` // text | json
}

// Account is a bot account on a remote judge.
type Account struct {
	Username string `env:"USERNAME"`
	Password string `env:"PASSWORD"`
}

// Configured reports whether both username and password are set.
func (a Account) Configured() bool { return a.Username != "" && a.Password != "" }

// Scraper tunes how we talk to remote judges.
type Scraper struct {
	RequestTimeout time.Duration `env:"SCRAPER_REQUEST_TIMEOUT" envDefault:"20s"`
	SearchTimeout  time.Duration `env:"SCRAPER_SEARCH_TIMEOUT" envDefault:"10s"`
	RatePerSecond  float64       `env:"SCRAPER_RATE_PER_SECOND" envDefault:"4"`
	Burst          int           `env:"SCRAPER_BURST" envDefault:"8"`
}

// Load reads the configuration from the environment.
func Load() (Config, error) {
	var cfg Config
	if err := env.Parse(&cfg); err != nil {
		return Config{}, fmt.Errorf("config: %w", err)
	}
	if cfg.Log.Format != "text" && cfg.Log.Format != "json" {
		return Config{}, fmt.Errorf("config: LOG_FORMAT must be text or json, got %q", cfg.Log.Format)
	}
	return cfg, nil
}
