package service

import (
	"context"
	"log/slog"
	"time"

	"github.com/nahidhasan98/ajudge/internal/domain"
	"github.com/nahidhasan98/ajudge/internal/judge"
	"golang.org/x/sync/errgroup"
)

// VerdictWorker polls remote judges for the verdicts of pending submissions
// and publishes every change. Work is claimed from the database with a
// lease, so it survives restarts and can run on several instances.
type VerdictWorker struct {
	repo        SubmissionRepository
	judges      *judge.Registry
	events      SubmissionEvents
	log         *slog.Logger
	kick        chan struct{}
	pollEvery   time.Duration
	batch       int
	concurrency int
	lease       time.Duration
	checkTO     time.Duration
	giveUpAfter time.Duration
}

func NewVerdictWorker(repo SubmissionRepository, judges *judge.Registry, events SubmissionEvents, log *slog.Logger) *VerdictWorker {
	return &VerdictWorker{
		repo: repo, judges: judges, events: events, log: log,
		kick:        make(chan struct{}, 1),
		pollEvery:   time.Second,
		batch:       32,
		concurrency: 8,
		lease:       time.Minute,
		checkTO:     20 * time.Second,
		giveUpAfter: 30 * time.Minute,
	}
}

// Kick asks the worker to look for due submissions now. It never blocks.
func (w *VerdictWorker) Kick() {
	select {
	case w.kick <- struct{}{}:
	default:
	}
}

// Run processes due submissions until ctx is cancelled. In-flight checks
// finish before it returns.
func (w *VerdictWorker) Run(ctx context.Context) {
	ticker := time.NewTicker(w.pollEvery)
	defer ticker.Stop()
	w.log.Info("verdict worker started")
	for {
		select {
		case <-ctx.Done():
			w.log.Info("verdict worker stopped")
			return
		case <-ticker.C:
		case <-w.kick:
		}
		// Keep draining while full batches come back.
		for ctx.Err() == nil && w.runOnce(ctx) == w.batch {
		}
	}
}

// runOnce claims one batch and checks it in parallel; it returns the batch size.
func (w *VerdictWorker) runOnce(ctx context.Context) int {
	due, err := w.repo.ClaimDue(ctx, w.batch, w.lease)
	if err != nil {
		if ctx.Err() == nil {
			w.log.Error("claiming due submissions failed", "err", err)
		}
		return 0
	}
	var g errgroup.Group
	g.SetLimit(w.concurrency)
	for _, d := range due {
		g.Go(func() error {
			// Detached so a shutdown lets this check finish and be saved;
			// it is still bounded by checkTO.
			w.check(context.WithoutCancel(ctx), d)
			return nil
		})
	}
	_ = g.Wait()
	return len(due)
}

func (w *VerdictWorker) check(ctx context.Context, d domain.DueCheck) {
	ctx, cancel := context.WithTimeout(ctx, w.checkTO)
	defer cancel()
	log := w.log.With("submission_id", d.ID, "oj", d.OJ, "run_id", d.RemoteID)

	if time.Since(d.CreatedAt) > w.giveUpAfter {
		w.save(ctx, log, d.ID, domain.Verdict{Status: domain.StatusJudgeError, Text: "The judge did not return a verdict"}, nil)
		return
	}

	j, err := w.judges.ForOJ(ctx, d.OJ)
	if err == nil {
		var v domain.Verdict
		v, err = j.Verdict(ctx, d.RemoteID)
		if err == nil {
			var next *time.Time
			if !v.Status.Final() {
				t := time.Now().Add(backoff(d.Attempts))
				next = &t
			}
			w.save(ctx, log, d.ID, v, next)
			return
		}
	}
	log.Warn("verdict check failed; retrying later", "attempt", d.Attempts+1, "err", err)
	if err := w.repo.Postpone(ctx, d.ID, time.Now().Add(backoff(d.Attempts+3))); err != nil {
		log.Error("postponing check failed", "err", err)
	}
}

func (w *VerdictWorker) save(ctx context.Context, log *slog.Logger, id int64, v domain.Verdict, next *time.Time) {
	if err := w.repo.UpdateVerdict(ctx, id, v, next); err != nil {
		log.Error("saving verdict failed", "err", err)
		return
	}
	sub, err := w.repo.ByID(ctx, id)
	if err != nil {
		log.Error("reloading submission failed", "err", err)
		return
	}
	sub.Source = ""
	w.events.Publish(sub, submissionTopics(sub)...)
	if v.Status.Final() {
		log.Info("verdict", "status", v.Status, "text", v.Text)
	}
}

var backoffSteps = []time.Duration{
	1 * time.Second, 2 * time.Second, 2 * time.Second, 3 * time.Second, 3 * time.Second,
	5 * time.Second, 5 * time.Second, 10 * time.Second, 10 * time.Second, 15 * time.Second,
}

// backoff is the wait before check number attempts+1: quick while a verdict
// usually arrives, slower for long queues.
func backoff(attempts int) time.Duration {
	if attempts < len(backoffSteps) {
		return backoffSteps[attempts]
	}
	return 30 * time.Second
}
