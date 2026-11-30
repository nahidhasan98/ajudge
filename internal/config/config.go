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
	HTTP     HTTP
	Log      Log
	Database Database
	App      App
	Session  Session
	SMTP     SMTP
	VJudge   Account `envPrefix:"VJUDGE_"`
	Toph     Account `envPrefix:"TOPH_"`
	Scraper  Scraper
	Signup   Signup
}

// HTTP configures the API server.
type HTTP struct {
	Addr            string        `env:"HTTP_ADDR" envDefault:":8080"`
	ReadTimeout     time.Duration `env:"HTTP_READ_TIMEOUT" envDefault:"15s"`
	WriteTimeout    time.Duration `env:"HTTP_WRITE_TIMEOUT" envDefault:"60s"`
	ShutdownTimeout time.Duration `env:"HTTP_SHUTDOWN_TIMEOUT" envDefault:"20s"`
	// TrustProxyHeaders takes the client address from X-Forwarded-For /
	// X-Real-IP. Turn it on only behind a reverse proxy that sets them;
	// otherwise clients could pick their own address and dodge rate limits.
	TrustProxyHeaders bool `env:"TRUST_PROXY_HEADERS" envDefault:"false"`
}

// Log configures structured logging.
type Log struct {
	Level  slog.Level `env:"LOG_LEVEL" envDefault:"info"`
	Format string     `env:"LOG_FORMAT" envDefault:"text"` // text | json
}

// Database configures PostgreSQL.
type Database struct {
	URL            string `env:"DATABASE_URL,required"`
	MigrateOnStart bool   `env:"MIGRATE_ON_START" envDefault:"true"`
}

// App holds settings about the public site.
type App struct {
	// BaseURL is where the frontend is served; used in emailed links.
	BaseURL string `env:"APP_BASE_URL" envDefault:"http://localhost:5173"`
}

// Session configures the login cookie.
type Session struct {
	Lifetime     time.Duration `env:"SESSION_LIFETIME" envDefault:"720h"`
	CookieSecure bool          `env:"COOKIE_SECURE" envDefault:"true"` // set false only for http://localhost
}

// SMTP configures outgoing email. With no Addr, emails are only logged.
type SMTP struct {
	Addr     string `env:"SMTP_ADDR"` // host:port, e.g. smtp.gmail.com:587
	Username string `env:"SMTP_USERNAME"`
	Password string `env:"SMTP_PASSWORD"`
	From     string `env:"SMTP_FROM" envDefault:"AJudge <no-reply@ajudge.net>"`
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

// Signup configures bot protection on the sign-up form. With both Turnstile
// keys set, sign-up requires a Cloudflare Turnstile check.
type Signup struct {
	TurnstileSiteKey string `env:"TURNSTILE_SITE_KEY"`
	TurnstileSecret  string `env:"TURNSTILE_SECRET"`
}

// Turnstile reports whether the human check is configured.
func (s Signup) Turnstile() bool { return s.TurnstileSiteKey != "" && s.TurnstileSecret != "" }
