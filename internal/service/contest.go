package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/nahidhasan98/ajudge/internal/domain"
	"golang.org/x/sync/errgroup"
)

const (
	defaultContestPage = 20
	maxContestPage     = 100
	// startSlack lets an owner pick "now" as the start time.
	startSlack = time.Minute
)

// ContestRepository stores contests.
type ContestRepository interface {
	Create(ctx context.Context, c domain.Contest) (domain.Contest, error)
	Update(ctx context.Context, c domain.Contest) (domain.Contest, error)
	Delete(ctx context.Context, id int64) error
	ByID(ctx context.Context, id int64) (domain.Contest, error)
	List(ctx context.Context, f domain.ContestFilter) ([]domain.Contest, error)
}

// ContestEntries reads the submissions the standings are built from.
type ContestEntries interface {
	ContestEntries(ctx context.Context, contestID int64) ([]domain.StandingsEntry, error)
}

// ContestSubmissions is the part of SubmissionService contests use.
type ContestSubmissions interface {
	Submit(ctx context.Context, userID int64, in domain.SubmitInput) (domain.Submission, error)
	List(ctx context.Context, viewerID int64, f domain.SubmissionFilter, revealHidden bool) ([]domain.Submission, error)
}

// ContestService runs contests: setup, submissions and standings.
type ContestService struct {
	repo     ContestRepository
	entries  ContestEntries
	subs     ContestSubmissions
	users    UserLookup
	problems ProblemReader
	log      *slog.Logger
	now      func() time.Time
}

func NewContestService(repo ContestRepository, entries ContestEntries, subs ContestSubmissions, users UserLookup,
	problems ProblemReader, log *slog.Logger) *ContestService {
	return &ContestService{repo: repo, entries: entries, subs: subs, users: users, problems: problems, log: log, now: time.Now}
}

// Create sets up a contest owned by ownerID.
func (s *ContestService) Create(ctx context.Context, ownerID int64, in domain.ContestInput) (domain.Contest, error) {
	c, err := s.build(ctx, ownerID, in)
	if err != nil {
		return domain.Contest{}, err
	}
	c.OwnerID = ownerID
	created, err := s.repo.Create(ctx, c)
	if err != nil {
		return domain.Contest{}, err
	}
	s.log.InfoContext(ctx, "contest created", "contest_id", created.ID, "owner_id", ownerID, "problems", len(created.Problems))
	return created, nil
}

// Update replaces a contest before it starts.
func (s *ContestService) Update(ctx context.Context, userID, id int64, in domain.ContestInput) (domain.Contest, error) {
	old, err := s.editable(ctx, userID, id)
	if err != nil {
		return domain.Contest{}, err
	}
	c, err := s.build(ctx, userID, in)
	if err != nil {
		return domain.Contest{}, err
	}
	c.ID, c.OwnerID = old.ID, old.OwnerID
	return s.repo.Update(ctx, c)
}

// Delete removes a contest before it starts.
func (s *ContestService) Delete(ctx context.Context, userID, id int64) error {
	if _, err := s.editable(ctx, userID, id); err != nil {
		return err
	}
	return s.repo.Delete(ctx, id)
}

// Get returns a contest. Until it starts, only the owner sees the problems.
func (s *ContestService) Get(ctx context.Context, viewerID, id int64) (domain.Contest, error) {
	c, err := s.repo.ByID(ctx, id)
	if err != nil {
		return domain.Contest{}, err
	}
	if ProblemsHidden(c, viewerID, s.now()) {
		c.Problems = nil
	}
	return c, nil
}

// ProblemsHidden reports whether viewer may not see the problem list yet.
func ProblemsHidden(c domain.Contest, viewerID int64, now time.Time) bool {
	return c.Phase(now) == domain.PhaseUpcoming && viewerID != c.OwnerID
}

// List returns one phase of contests.
func (s *ContestService) List(ctx context.Context, f domain.ContestFilter) ([]domain.Contest, error) {
	switch f.Phase {
	case domain.PhaseUpcoming, domain.PhaseRunning, domain.PhaseEnded:
	case "":
		f.Phase = domain.PhaseRunning
	default:
		return nil, fmt.Errorf("%w: phase is upcoming, running or ended", domain.ErrInvalidInput)
	}
	switch {
	case f.Limit <= 0:
		f.Limit = defaultContestPage
	case f.Limit > maxContestPage:
		f.Limit = maxContestPage
	}
	f.Offset = max(f.Offset, 0)
	return s.repo.List(ctx, f)
}

// ContestSubmitInput is a solution for a contest problem.
type ContestSubmitInput struct {
	Label      string
	LanguageID string
	Source     string
}

// Submit sends a solution for a running contest.
func (s *ContestService) Submit(ctx context.Context, userID, contestID int64, in ContestSubmitInput) (domain.Submission, error) {
	c, err := s.repo.ByID(ctx, contestID)
	if err != nil {
		return domain.Submission{}, err
	}
	now := s.now()
	if c.Phase(now) != domain.PhaseRunning {
		return domain.Submission{}, domain.ErrContestClosed
	}
	p, ok := c.ProblemByLabel(in.Label)
	if !ok {
		return domain.Submission{}, fmt.Errorf("%w: the contest has no problem %q", domain.ErrInvalidInput, in.Label)
	}
	entry := &domain.ContestEntry{ContestID: c.ID, Label: p.Label}
	if c.FrozenAt(now) {
		ends := c.EndsAt
		entry.HiddenUntil = &ends
	}
	return s.subs.Submit(ctx, userID, domain.SubmitInput{
		Problem: p.Problem, LanguageID: in.LanguageID, Source: in.Source, Contest: entry,
	})
}

// Submissions lists a contest's submissions as viewer may see them.
func (s *ContestService) Submissions(ctx context.Context, viewerID, contestID int64, f domain.SubmissionFilter) ([]domain.Submission, error) {
	c, err := s.repo.ByID(ctx, contestID)
	if err != nil {
		return nil, err
	}
	f.Contest = c.ID
	f.Label = strings.ToUpper(f.Label)
	return s.subs.List(ctx, viewerID, f, viewerID != 0 && viewerID == c.OwnerID)
}

// Standings computes the scoreboard as viewer may see it.
func (s *ContestService) Standings(ctx context.Context, viewerID, contestID int64) (domain.Contest, domain.Standings, error) {
	c, err := s.repo.ByID(ctx, contestID)
	if err != nil {
		return domain.Contest{}, domain.Standings{}, err
	}
	now := s.now()
	if ProblemsHidden(c, viewerID, now) {
		c.Problems = nil
		return c, domain.Standings{Problems: []domain.ProblemStat{}, Rows: []domain.StandingRow{}}, nil
	}
	entries, err := s.entries.ContestEntries(ctx, c.ID)
	if err != nil {
		return domain.Contest{}, domain.Standings{}, err
	}
	return c, domain.ComputeStandings(c, entries, viewerID, now), nil
}

// editable loads a contest the user may still change.
func (s *ContestService) editable(ctx context.Context, userID, id int64) (domain.Contest, error) {
	c, err := s.repo.ByID(ctx, id)
	if err != nil {
		return domain.Contest{}, err
	}
	if c.OwnerID != userID {
		return domain.Contest{}, fmt.Errorf("%w: only the contest owner can change it", domain.ErrForbidden)
	}
	if c.Phase(s.now()) != domain.PhaseUpcoming {
		return domain.Contest{}, fmt.Errorf("%w: the contest has started and can no longer be changed", domain.ErrForbidden)
	}
	return c, nil
}

// build validates input and resolves every problem on its judge.
func (s *ContestService) build(ctx context.Context, ownerID int64, in domain.ContestInput) (domain.Contest, error) {
	if err := in.Validate(); err != nil {
		return domain.Contest{}, err
	}
	u, err := s.users.ByID(ctx, ownerID)
	if err != nil {
		return domain.Contest{}, err
	}
	if !u.EmailVerified() {
		return domain.Contest{}, fmt.Errorf("%w: confirm your email address before creating a contest", domain.ErrForbidden)
	}
	if in.StartsAt.Before(s.now().Add(-startSlack)) {
		return domain.Contest{}, fmt.Errorf("%w: the start time is in the past", domain.ErrInvalidInput)
	}

	probs := make([]domain.ContestProblem, len(in.Problems))
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(4)
	for i, ref := range in.Problems {
		g.Go(func() error {
			p, err := s.problems.Problem(gctx, ref)
			switch {
			case errors.Is(err, domain.ErrNotFound), errors.Is(err, domain.ErrUnsupportedJudge):
				return fmt.Errorf("%w: problem %s was not found", domain.ErrInvalidInput, ref)
			case err != nil:
				return err
			case !p.SubmitAllowed:
				return fmt.Errorf("%w: %s does not accept submissions through AJudge", domain.ErrInvalidInput, ref)
			}
			probs[i] = domain.ContestProblem{Label: domain.ContestLabel(i), Problem: ref, Title: p.Title}
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return domain.Contest{}, err
	}

	c := domain.Contest{
		Title: in.Title, Description: in.Description, StartsAt: in.StartsAt.UTC(),
		EndsAt: in.StartsAt.Add(in.Duration).UTC(), Problems: probs,
	}
	if in.Freeze > 0 {
		f := c.EndsAt.Add(-in.Freeze)
		c.FreezeAt = &f
	}
	return c, nil
}
