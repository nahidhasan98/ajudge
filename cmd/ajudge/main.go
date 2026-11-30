// Command ajudge runs the AJudge API server.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/alexedwards/scs/pgxstore"
	"github.com/alexedwards/scs/v2"
	"github.com/joho/godotenv"
	"github.com/nahidhasan98/ajudge/internal/config"
	"github.com/nahidhasan98/ajudge/internal/domain"
	"github.com/nahidhasan98/ajudge/internal/handler"
	"github.com/nahidhasan98/ajudge/internal/judge"
	"github.com/nahidhasan98/ajudge/internal/judge/toph"
	"github.com/nahidhasan98/ajudge/internal/judge/vjudge"
	"github.com/nahidhasan98/ajudge/internal/judge/webclient"
	"github.com/nahidhasan98/ajudge/internal/live"
	"github.com/nahidhasan98/ajudge/internal/mail"
	"github.com/nahidhasan98/ajudge/internal/repository/postgres"
	"github.com/nahidhasan98/ajudge/internal/security/turnstile"
	"github.com/nahidhasan98/ajudge/internal/service"
	"github.com/nahidhasan98/ajudge/web"
)

func main() {
	// `ajudge healthcheck` is the container health probe: the image has no
	// shell or curl.
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck())
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "ajudge:", err)
		os.Exit(1)
	}
}

func run() error {
	// .env is for local development only; in production the environment is set directly.
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("loading .env: %w", err)
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log := newLogger(cfg.Log)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Judges, in priority order: a direct adapter wins over VJudge for the same OJ.
	newWeb := func(name string) *webclient.Client {
		return webclient.New(webclient.Options{
			Name:          name,
			Timeout:       cfg.Scraper.RequestTimeout,
			RatePerSecond: cfg.Scraper.RatePerSecond,
			Burst:         cfg.Scraper.Burst,
		})
	}
	registry := judge.NewRegistry(
		toph.New(newWeb("Toph"), judge.Credentials(cfg.Toph), ""),
		vjudge.New(newWeb("VJudge"), judge.Credentials(cfg.VJudge), ""),
	)
	for name, acc := range map[string]config.Account{"VJudge": cfg.VJudge, "Toph": cfg.Toph} {
		if !acc.Configured() {
			log.Warn("no bot account configured; login-only features will fail", "judge", name)
		}
	}

	// Database
	pool, err := postgres.Connect(ctx, cfg.Database.URL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if cfg.Database.MigrateOnStart {
		if err := postgres.Migrate(ctx, pool); err != nil {
			return err
		}
	}

	// Email goes out from a background goroutine.
	var sender mail.Sender = mail.LogSender{Log: log}
	if cfg.SMTP.Addr != "" {
		sender = mail.SMTP{Addr: cfg.SMTP.Addr, Username: cfg.SMTP.Username, Password: cfg.SMTP.Password, From: cfg.SMTP.From}
	} else {
		log.Warn("SMTP_ADDR not set; emails will only be logged")
	}
	mailQueue := mail.NewQueue(sender, log, 256)

	// Server-side sessions stored in Postgres.
	sessions := scs.New()
	sessions.Store = pgxstore.New(pool)
	sessions.Lifetime = cfg.Session.Lifetime
	sessions.Cookie.Name = "ajudge_session"
	sessions.Cookie.HttpOnly = true
	sessions.Cookie.SameSite = http.SameSiteLaxMode
	sessions.Cookie.Secure = cfg.Session.CookieSecure
	sessions.Cookie.Persist = true

	// Services and handlers
	users := postgres.NewUserRepo(pool)
	subRepo := postgres.NewSubmissionRepo(pool)
	hub := live.NewHub[domain.Submission](32)
	problems := service.NewProblemService(registry, postgres.NewProblemCache(pool), cfg.Scraper.SearchTimeout, log)
	auth := service.NewAuthService(users, mailQueue, cfg.App.BaseURL, log)
	var siteKey string
	if cfg.Signup.Turnstile() {
		auth.RequireHumanCheck(turnstile.New(cfg.Signup.TurnstileSecret))
		siteKey = cfg.Signup.TurnstileSiteKey
	} else {
		log.Info("sign-up human check off (set TURNSTILE_SITE_KEY and TURNSTILE_SECRET to turn it on)")
	}

	// The verdict worker polls judges for pending submissions in the background.
	worker := service.NewVerdictWorker(subRepo, registry, hub, log)
	workerCtx, stopWorker := context.WithCancel(context.Background())
	defer stopWorker()
	var bg sync.WaitGroup
	bg.Add(1)
	go func() {
		defer bg.Done()
		worker.Run(workerCtx)
	}()
	submissions := service.NewSubmissionService(subRepo, users, problems, registry, hub, worker.Kick, log)
	contests := service.NewContestService(postgres.NewContestRepo(pool), subRepo, submissions, users, problems, log)

	// Closed when shutdown starts so open event streams end and Shutdown can finish.
	streamsDone := make(chan struct{})
	appSessions := handler.NewSessions(sessions)
	// The frontend is embedded when built with -tags embedweb (make build).
	var webHandler http.Handler
	if dist := web.Dist(); dist != nil {
		if webHandler, err = handler.SPA(dist, handler.SPAOptions{Turnstile: cfg.Signup.Turnstile()}); err != nil {
			return err
		}
	} else {
		log.Info("frontend not embedded; run the Vite dev server in web/ (npm run dev)")
	}

	router := handler.NewRouter(handler.Deps{
		Log:               log,
		Sessions:          sessions,
		Problems:          handler.NewProblemHandler(problems, log),
		Auth:              handler.NewAuthHandler(auth, appSessions, log),
		Submissions:       handler.NewSubmissionHandler(submissions, hub, appSessions, streamsDone, log),
		Contests:          handler.NewContestHandler(contests, hub, appSessions, streamsDone, log),
		Profiles:          handler.NewProfileHandler(service.NewProfileService(users, postgres.NewStatsRepo(pool)), log),
		Web:               webHandler,
		Public:            handler.PublicConfig{TurnstileSiteKey: siteKey},
		TrustProxyHeaders: cfg.HTTP.TrustProxyHeaders,
	})

	srv := &http.Server{
		Addr:              cfg.HTTP.Addr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       cfg.HTTP.ReadTimeout,
		WriteTimeout:      cfg.HTTP.WriteTimeout,
	}
	var closeStreams sync.Once
	srv.RegisterOnShutdown(func() { closeStreams.Do(func() { close(streamsDone) }) })

	serveErr := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", cfg.HTTP.Addr)
		serveErr <- srv.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		log.Info("shutting down")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.HTTP.ShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	stopWorker()
	bg.Wait()
	if err := mailQueue.Close(shutdownCtx); err != nil {
		log.Error("email queue", "err", err)
	}
	log.Info("stopped")
	return nil
}

func newLogger(c config.Log) *slog.Logger {
	opts := &slog.HandlerOptions{Level: c.Level}
	if c.Format == "json" {
		return slog.New(slog.NewJSONHandler(os.Stdout, opts))
	}
	return slog.New(slog.NewTextHandler(os.Stdout, opts))
}

// healthcheck asks this server's /healthz; 0 means healthy.
func healthcheck() int {
	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	if strings.HasPrefix(addr, ":") {
		addr = "127.0.0.1" + addr
	}
	c := &http.Client{Timeout: 3 * time.Second}
	res, err := c.Get("http://" + addr + "/healthz")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		fmt.Fprintln(os.Stderr, "status", res.StatusCode)
		return 1
	}
	return 0
}
