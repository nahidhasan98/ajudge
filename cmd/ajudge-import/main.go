// Command ajudge-import copies AJudge v1 data from MongoDB into the v2
// Postgres database: users, submissions and contests, keeping their IDs so
// old links still point at the same things.
//
//	DATABASE_URL=postgres://... ajudge-import -mongo mongodb://127.0.0.1:27017 -db ajudge
//
// It runs in one transaction and refuses to touch a database that already
// has users, submissions or contests. Not imported: the v1 problem title
// cache (only used to fill missing titles), OJ rank counters, Discord
// notification logs, contest clarifications and pending email tokens.
package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"
	"github.com/nahidhasan98/ajudge/internal/domain"
	"github.com/nahidhasan98/ajudge/internal/legacy"
	"github.com/nahidhasan98/ajudge/internal/repository/postgres"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "ajudge-import:", err)
		os.Exit(1)
	}
}

type source struct {
	users       []legacy.User
	submissions []legacy.Submission
	contests    []legacy.Contest
	titles      map[[2]string]string // (OJ, pNum) → title from the v1 problem cache
}

func run() error {
	mongoURI := flag.String("mongo", "mongodb://127.0.0.1:27017", "MongoDB URI of the v1 data")
	mongoDB := flag.String("db", "ajudge", "MongoDB database name")
	dryRun := flag.Bool("dry-run", false, "map everything and report, then roll back")
	flag.Parse()

	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	pgURL := os.Getenv("DATABASE_URL")
	if pgURL == "" {
		return errors.New("DATABASE_URL is not set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	src, err := readMongo(ctx, *mongoURI, *mongoDB)
	if err != nil {
		return err
	}
	fmt.Printf("read %d users, %d submissions, %d contests, %d cached titles\n",
		len(src.users), len(src.submissions), len(src.contests), len(src.titles))

	pool, err := postgres.Connect(ctx, pgURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := postgres.Migrate(ctx, pool); err != nil {
		return err
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit

	var existing int
	if err := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM users) + (SELECT count(*) FROM submissions) + (SELECT count(*) FROM contests)`).Scan(&existing); err != nil {
		return err
	}
	if existing > 0 {
		return errors.New("the target database already has users, submissions or contests; import into an empty one")
	}

	// Sessions and email tokens name user IDs; imported users reuse v1 IDs,
	// so a leftover session could sign someone in as an imported user.
	if _, err := tx.Exec(ctx, `DELETE FROM sessions; DELETE FROM user_tokens`); err != nil {
		return err
	}

	rep, err := load(ctx, tx, src)
	if err != nil {
		return err
	}
	rep.print()

	if *dryRun {
		fmt.Println("dry run: rolled back")
		return nil
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	fmt.Println("committed")
	return nil
}

func readMongo(ctx context.Context, uri, name string) (source, error) {
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(uri))
	if err != nil {
		return source{}, fmt.Errorf("mongo: %w", err)
	}
	defer client.Disconnect(context.Background()) //nolint:errcheck
	db := client.Database(name)

	var s source
	if err := readAll(ctx, db.Collection("user"), &s.users); err != nil {
		return s, err
	}
	if len(s.users) == 0 {
		return s, fmt.Errorf("mongo database %q has no users; is -db right?", name)
	}
	if err := readAll(ctx, db.Collection("submission"), &s.submissions); err != nil {
		return s, err
	}
	if err := readAll(ctx, db.Collection("contest"), &s.contests); err != nil {
		return s, err
	}
	var probs []struct {
		OJ    string `bson:"OJ"`
		PNum  string `bson:"pNum"`
		PName string `bson:"pName"`
	}
	if err := readAll(ctx, db.Collection("problem"), &probs); err != nil {
		return s, err
	}
	s.titles = make(map[[2]string]string, len(probs))
	for _, p := range probs {
		s.titles[[2]string{p.OJ, p.PNum}] = p.PName
	}
	return s, nil
}

func readAll[T any](ctx context.Context, c *mongo.Collection, out *[]T) error {
	cur, err := c.Find(ctx, bson.D{})
	if err != nil {
		return fmt.Errorf("mongo %s: %w", c.Name(), err)
	}
	if err := cur.All(ctx, out); err != nil {
		return fmt.Errorf("mongo %s: %w", c.Name(), err)
	}
	return nil
}

type report struct {
	users, verified, submissions, contests, contestProblems int
	renamed                                                 [][2]string
	skipped                                                 []string
	statuses                                                map[domain.VerdictStatus]int
}

func (r *report) skip(format string, args ...any) {
	r.skipped = append(r.skipped, fmt.Sprintf(format, args...))
}

func (r report) print() {
	fmt.Printf("imported %d users (%d with a confirmed email), %d contests with %d problems, %d submissions\n",
		r.users, r.verified, r.contests, r.contestProblems, r.submissions)
	keys := make([]string, 0, len(r.statuses))
	for k := range r.statuses {
		keys = append(keys, string(k))
	}
	slices.Sort(keys)
	for _, k := range keys {
		fmt.Printf("  %-6s %d\n", k, r.statuses[domain.VerdictStatus(k)])
	}
	if len(r.renamed) > 0 {
		fmt.Printf("%d usernames changed to fit the v2 rules:\n", len(r.renamed))
		for _, p := range r.renamed {
			fmt.Printf("  %q → %s\n", p[0], p[1])
		}
	}
	if len(r.skipped) > 0 {
		fmt.Printf("%d records skipped:\n", len(r.skipped))
		for _, s := range r.skipped {
			fmt.Println("  " + s)
		}
	}
}

func load(ctx context.Context, tx pgx.Tx, src source) (report, error) {
	rep := report{statuses: map[domain.VerdictStatus]int{}}

	// Users, oldest ID first so an older account keeps a contested name.
	users := slices.Clone(src.users)
	slices.SortFunc(users, func(a, b legacy.User) int { return cmp.Compare(a.UserID, b.UserID) })
	names := legacy.Usernames(users)
	byName := map[string]int64{} // exact v1 username → ID (v1 compared case-sensitively)
	b := &pgx.Batch{}
	for _, u := range users {
		created := time.Unix(u.CreatedAt, 0).UTC()
		var verified *time.Time
		if u.IsVerified {
			verified = &created
			rep.verified++
		}
		if names[u.UserID] != u.Username {
			rep.renamed = append(rep.renamed, [2]string{u.Username, names[u.UserID]})
		}
		byName[u.Username] = u.UserID
		b.Queue(`INSERT INTO users (id, username, email, full_name, password_hash, email_verified_at, created_at, updated_at)
			OVERRIDING SYSTEM VALUE VALUES ($1, $2, $3, $4, $5, $6, $7, $7)`,
			u.UserID, names[u.UserID], strings.TrimSpace(u.Email), strings.TrimSpace(u.FullName), u.Password, verified, created)
		rep.users++
	}
	if err := tx.SendBatch(ctx, b).Close(); err != nil {
		return rep, fmt.Errorf("users: %w", err)
	}

	// Contests and their problems.
	contests := map[int64]time.Time{} // ID → start, for submissions
	b = &pgx.Batch{}
	for _, c := range src.contests {
		owner, ok := byName[c.Author]
		if !ok {
			rep.skip("contest %d %q: author %q not found", c.ContestID, c.Title, c.Author)
			continue
		}
		dur, ok := legacy.Duration(c.Duration)
		if !ok || dur <= 0 {
			rep.skip("contest %d %q: bad duration %q", c.ContestID, c.Title, c.Duration)
			continue
		}
		start := time.Unix(c.StartAt, 0).UTC()
		end := start.Add(dur)
		var freezeAt *time.Time
		if f, ok := legacy.Duration(c.FrozenTime); ok && f > 0 {
			t := end.Add(-min(f, dur))
			freezeAt = &t
		}
		title := strings.TrimSpace(c.Title)
		if title == "" {
			title = fmt.Sprintf("Contest %d", c.ContestID)
		}
		if utf8.RuneCountInString(title) > domain.MaxContestTitle {
			title = string([]rune(title)[:domain.MaxContestTitle])
		}
		b.Queue(`INSERT INTO contests (id, owner_id, title, starts_at, ends_at, freeze_at, created_at, updated_at)
			OVERRIDING SYSTEM VALUE VALUES ($1, $2, $3, $4, $5, $6, $4, $4)`,
			c.ContestID, owner, title, start, end, freezeAt)
		contests[c.ContestID] = start
		rep.contests++

		seenLabel, seenProblem := map[string]bool{}, map[[2]string]bool{}
		for _, p := range c.ProblemSet {
			label := strings.ToUpper(strings.TrimSpace(p.SerialIndex))
			key := [2]string{p.OJ, p.PNum}
			if label == "" || seenLabel[label] || seenProblem[key] {
				rep.skip("contest %d problem %s %s %s: duplicate or unlabelled", c.ContestID, p.SerialIndex, p.OJ, p.PNum)
				continue
			}
			seenLabel[label], seenProblem[key] = true, true
			b.Queue(`INSERT INTO contest_problems (contest_id, label, oj, problem_id, title) VALUES ($1, $2, $3, $4, $5)`,
				c.ContestID, label, p.OJ, p.PNum, cmp.Or(strings.TrimSpace(p.CustomName), p.PName))
			rep.contestProblems++
		}
	}
	if err := tx.SendBatch(ctx, b).Close(); err != nil {
		return rep, fmt.Errorf("contests: %w", err)
	}

	// Submissions. All are final: v1 is gone, nothing will re-check them.
	b = &pgx.Batch{}
	for _, s := range src.submissions {
		uid, ok := byName[s.Username]
		if !ok {
			rep.skip("submission %d: user %q not found", s.SubID, s.Username)
			continue
		}
		status, text := legacy.Verdict(s.Verdict)
		rep.statuses[status]++
		var contestID *int64
		var label *string
		if id := int64(s.ContestID); id > 0 {
			if _, ok := contests[id]; ok {
				contestID = &id
				l := strings.ToUpper(strings.TrimSpace(s.SerialIndex))
				label = &l
			}
		}
		title := cmp.Or(strings.TrimSpace(s.PName), src.titles[[2]string{s.OJ, s.PNum}])
		timeMS, memKB := legacy.TimeMS(s.TimeExec), legacy.MemoryKB(s.MemoryExec)
		if !legacy.HasFigures(status) {
			timeMS, memKB = nil, nil // v1 stored "0 ms" when there was nothing to measure
		}
		created := time.Unix(s.SubmittedAt, 0).UTC()
		b.Queue(`INSERT INTO submissions (id, user_id, oj, problem_id, problem_title, language_id, language_name, source,
				judge, remote_run_id, status, verdict_text, time_ms, memory_kb, contest_id, contest_label, created_at, updated_at)
			OVERRIDING SYSTEM VALUE VALUES ($1, $2, $3, $4, $5, '', $6, $7, 'v1', $8, $9, $10, $11, $12, $13, $14, $15, $15)`,
			s.SubID, uid, s.OJ, s.PNum, title, strings.TrimSpace(s.Language), s.SourceCode,
			s.VID, string(status), text, timeMS, memKB, contestID, label, created)
		rep.submissions++
	}
	if err := tx.SendBatch(ctx, b).Close(); err != nil {
		return rep, fmt.Errorf("submissions: %w", err)
	}

	// New rows must get IDs after the imported ones.
	for _, t := range []string{"users", "submissions", "contests"} {
		if _, err := tx.Exec(ctx, fmt.Sprintf(
			`SELECT setval(pg_get_serial_sequence('%[1]s', 'id'), GREATEST((SELECT max(id) FROM %[1]s), 1))`, t)); err != nil {
			return rep, fmt.Errorf("%s sequence: %w", t, err)
		}
	}
	return rep, nil
}
