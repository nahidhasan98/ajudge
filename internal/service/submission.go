package service

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"github.com/nahidhasan98/ajudge/internal/domain"
	"github.com/nahidhasan98/ajudge/internal/judge"
	"golang.org/x/time/rate"
)

const (
	firstCheckDelay = 2 * time.Second
)

// SubmissionRepository stores submissions.
type SubmissionRepository interface {
	Create(ctx context.Context, s domain.Submission, nextCheck time.Time) (domain.Submission, error)
	ByID(ctx context.Context, id int64) (domain.Submission, error)
	List(ctx context.Context, f domain.SubmissionFilter) ([]domain.Submission, error)
	ClaimDue(ctx context.Context, limit int, lease time.Duration) ([]domain.DueCheck, error)
	UpdateVerdict(ctx context.Context, id int64, v domain.Verdict, nextCheck *time.Time) error
	Postpone(ctx context.Context, id int64, next time.Time) error
}

// UserLookup loads users.
type UserLookup interface {
	ByID(ctx context.Context, id int64) (domain.User, error)
}

// ProblemReader reads statements and languages (ProblemService).
type ProblemReader interface {
	Problem(ctx context.Context, ref domain.ProblemRef) (domain.Problem, error)
	Languages(ctx context.Context, ref domain.ProblemRef) ([]domain.Language, error)
}

// SubmissionEvents publishes submission updates to live subscribers.
type SubmissionEvents interface {
	Publish(s domain.Submission, topics ...string)
}

// UserTopic is the live-update topic for one user's submissions.
func UserTopic(userID int64) string { return "user:" + strconv.FormatInt(userID, 10) }

// ContestTopic is the live-update topic for a contest's submissions.
// Subscribers must apply the freeze themselves (see Submission.VerdictHidden).
func ContestTopic(contestID int64) string { return "contest:" + strconv.FormatInt(contestID, 10) }

func submissionTopics(s domain.Submission) []string {
	if s.ContestID != 0 {
		return []string{UserTopic(s.UserID), ContestTopic(s.ContestID)}
	}
	return []string{UserTopic(s.UserID)}
}

// SubmissionService sends solutions to judges and lists them.
type SubmissionService struct {
	repo     SubmissionRepository
	users    UserLookup
	problems ProblemReader
	judges   *judge.Registry
	events   SubmissionEvents
	log      *slog.Logger
	kick     func() // wakes the verdict worker; may be nil
	limiter  *userLimiter
	now      func() time.Time
}

func NewSubmissionService(repo SubmissionRepository, users UserLookup, problems ProblemReader, judges *judge.Registry,
	events SubmissionEvents, kick func(), log *slog.Logger) *SubmissionService {
	return &SubmissionService{
		repo: repo, users: users, problems: problems, judges: judges, events: events, kick: kick, log: log,
		// a burst of 3, then one submission every 5 seconds per user
		limiter: newUserLimiter(rate.Every(5*time.Second), 3),
		now:     time.Now,
	}
}

// Submit checks the request, sends it to the remote judge and stores it.
// The verdict is filled in later by the VerdictWorker.
func (s *SubmissionService) Submit(ctx context.Context, userID int64, in domain.SubmitInput) (domain.Submission, error) {
	if err := in.Validate(); err != nil {
		return domain.Submission{}, err
	}
	u, err := s.users.ByID(ctx, userID)
	if err != nil {
		return domain.Submission{}, err
	}
	if !u.EmailVerified() {
		return domain.Submission{}, fmt.Errorf("%w: confirm your email address before submitting", domain.ErrForbidden)
	}
	if !s.limiter.allow(userID) {
		return domain.Submission{}, domain.ErrRateLimited
	}

	j, err := s.judges.ForOJ(ctx, in.Problem.OJ)
	if err != nil {
		return domain.Submission{}, err
	}
	p, err := s.problems.Problem(ctx, in.Problem)
	if err != nil {
		return domain.Submission{}, err
	}
	if !p.SubmitAllowed {
		return domain.Submission{}, domain.ErrSubmitNotAllowed
	}
	langs, err := s.problems.Languages(ctx, in.Problem)
	if err != nil {
		return domain.Submission{}, err
	}
	langName := ""
	for _, l := range langs {
		if l.ID == in.LanguageID {
			langName = l.Name
			break
		}
	}
	if langName == "" {
		return domain.Submission{}, fmt.Errorf("%w: this language is not available for the problem", domain.ErrInvalidInput)
	}

	runID, err := j.Submit(ctx, domain.SubmitRequest{Problem: in.Problem, LanguageID: in.LanguageID, Source: in.Source})
	if err != nil {
		return domain.Submission{}, err
	}

	// The judge has the solution now; store it even if the client went away.
	rec := domain.Submission{
		UserID: userID, Problem: in.Problem, ProblemTitle: p.Title,
		LanguageID: in.LanguageID, LanguageName: langName, Source: in.Source,
		Judge: j.Name(), RemoteID: runID,
		Verdict: domain.Verdict{Status: domain.StatusQueued, Text: "Queued"},
	}
	if c := in.Contest; c != nil {
		rec.ContestID, rec.ContestLabel, rec.HiddenUntil = c.ContestID, c.Label, c.HiddenUntil
	}
	sub, err := s.repo.Create(context.WithoutCancel(ctx), rec, s.now().Add(firstCheckDelay))
	if err != nil {
		s.log.ErrorContext(ctx, "submission accepted by judge but not stored", "judge", j.Name(), "run_id", runID, "err", err)
		return domain.Submission{}, err
	}
	s.log.InfoContext(ctx, "submitted", "submission_id", sub.ID, "user_id", userID, "problem", in.Problem.String(), "run_id", runID)

	if s.kick != nil {
		s.kick()
	}
	public := sub
	public.Source = ""
	s.events.Publish(public, submissionTopics(public)...)
	return sub, nil
}

// Get returns one submission. Source code is only shown to its author.
func (s *SubmissionService) Get(ctx context.Context, viewerID, id int64) (domain.Submission, error) {
	sub, err := s.repo.ByID(ctx, id)
	if err != nil {
		return domain.Submission{}, err
	}
	if sub.UserID != viewerID {
		sub.Source = ""
	}
	if sub.VerdictHidden(viewerID, s.now()) {
		sub = sub.WithoutVerdict()
	}
	return sub, nil
}

// List returns a page of submissions (never with source code). Verdicts
// hidden by a contest freeze are replaced unless the viewer wrote them or
// revealHidden is set (for the contest owner).
func (s *SubmissionService) List(ctx context.Context, viewerID int64, f domain.SubmissionFilter, revealHidden bool) ([]domain.Submission, error) {
	f.Limit = f.PageSize()
	subs, err := s.repo.List(ctx, f)
	if err != nil {
		return nil, err
	}
	if !revealHidden {
		now := s.now()
		for i := range subs {
			if subs[i].VerdictHidden(viewerID, now) {
				subs[i] = subs[i].WithoutVerdict()
			}
		}
	}
	return subs, nil
}

// userLimiter is a token bucket per user id.
type userLimiter struct {
	mu    sync.Mutex
	users map[int64]*rate.Limiter
	every rate.Limit
	burst int
}

func newUserLimiter(every rate.Limit, burst int) *userLimiter {
	return &userLimiter{users: map[int64]*rate.Limiter{}, every: every, burst: burst}
}

func (l *userLimiter) allow(id int64) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	lim, ok := l.users[id]
	if !ok {
		if len(l.users) > 50_000 { // full buckets carry no state worth keeping
			l.users = map[int64]*rate.Limiter{}
		}
		lim = rate.NewLimiter(l.every, l.burst)
		l.users[id] = lim
	}
	return lim.Allow()
}
