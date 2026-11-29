// Package vjudge is the adapter for vjudge.net, which proxies many origin
// judges (HDU, AtCoder, UVA, ...) and submits through its own bot accounts.
package vjudge

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/nahidhasan98/ajudge/internal/domain"
	"github.com/nahidhasan98/ajudge/internal/judge"
	"github.com/nahidhasan98/ajudge/internal/judge/webclient"
)

const (
	defaultBaseURL = "https://vjudge.net"
	configTTL      = 6 * time.Hour
	searchPageSize = "100"
)

// Adapter implements judge.Judge for VJudge.
type Adapter struct {
	base  string
	web   *webclient.Client
	creds judge.Credentials

	loginMu  sync.Mutex
	loggedIn atomic.Bool

	cfgMu sync.Mutex
	cfg   *siteConfig
	cfgAt time.Time
}

var _ judge.Judge = (*Adapter)(nil)

// New creates the adapter. baseURL is empty in production (tests point it at
// a local server).
func New(web *webclient.Client, creds judge.Credentials, baseURL string) *Adapter {
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	return &Adapter{base: strings.TrimSuffix(baseURL, "/"), web: web, creds: creds}
}

func (a *Adapter) Name() string { return "VJudge" }

// OJs returns the origin judges VJudge currently marks alive.
func (a *Adapter) OJs(ctx context.Context) ([]string, error) {
	cfg, err := a.config(ctx)
	if err != nil {
		return nil, err
	}
	return cfg.aliveOJs(), nil
}

func (a *Adapter) Search(ctx context.Context, q domain.SearchQuery) ([]domain.ProblemSummary, error) {
	// Guests now get empty results, so log in first. If login fails we still
	// try: VJudge may change that again.
	_ = a.ensureLogin(ctx)

	oj := q.OJ
	if oj == "" {
		oj = "All"
	}
	params := url.Values{
		"draw": {"1"}, "start": {"0"}, "length": {searchPageSize},
		"sortDir": {"desc"}, "sortCol": {"5"}, "category": {"all"}, "source": {""},
		"OJId": {oj}, "probNum": {""}, "title": {""},
	}
	text := strings.TrimSpace(q.Text)
	if looksLikeProblemNumber(text) {
		params.Set("probNum", text)
	} else {
		params.Set("title", text)
	}

	resp, err := a.get(ctx, "/problem/data?"+params.Encode(), true)
	if err != nil {
		return nil, err
	}
	items, err := parseSearch(resp.Body)
	if err != nil {
		return nil, err
	}

	cfg, err := a.config(ctx)
	if err != nil {
		return items, nil
	}
	alive := items[:0]
	for _, it := range items {
		if cfg.RemoteOJs[it.Ref.OJ].IsAlive {
			alive = append(alive, it)
		}
	}
	return alive, nil
}

// looksLikeProblemNumber treats "1000", "abc312_d", "1A" as ids and
// anything with spaces or no digit as a title.
func looksLikeProblemNumber(s string) bool {
	if s == "" || strings.ContainsAny(s, " \t") {
		return false
	}
	return strings.IndexFunc(s, unicode.IsDigit) >= 0
}

func (a *Adapter) Problem(ctx context.Context, ref domain.ProblemRef) (domain.Problem, error) {
	if err := a.ensureLogin(ctx); err != nil { // problem pages redirect guests to login
		return domain.Problem{}, err
	}
	path := problemPath(ref)
	resp, err := a.get(ctx, path, false)
	if err != nil {
		return domain.Problem{}, err
	}
	if resp.Status == http.StatusNotFound {
		return domain.Problem{}, fmt.Errorf("%w: %s", domain.ErrNotFound, ref)
	}
	page, ok, err := parseProblemPage(resp.Body)
	if err != nil {
		return domain.Problem{}, err
	}
	if !ok {
		return domain.Problem{}, fmt.Errorf("%w: %s", domain.ErrNotFound, ref)
	}

	p := domain.Problem{
		Ref:           ref,
		Title:         page.Title,
		OriginURL:     a.base + path,
		Limits:        page.Data.limits(),
		SubmitAllowed: page.Data.botSubmitAllowed(),
	}

	descPath, ok := page.Data.descriptionPath()
	if !ok {
		return p, nil
	}
	descResp, err := a.get(ctx, descPath, false)
	if err != nil {
		return domain.Problem{}, err
	}
	cdn := ""
	if cfg, err := a.config(ctx); err == nil {
		cdn = cfg.CDNBaseURL
	}
	p.Sections, p.Samples, err = parseDescription(descResp.Body, cdn)
	if err != nil {
		return domain.Problem{}, err
	}
	return p, nil
}

func (a *Adapter) Languages(ctx context.Context, ref domain.ProblemRef) ([]domain.Language, error) {
	cfg, err := a.config(ctx)
	if err != nil {
		return nil, err
	}
	if _, ok := cfg.RemoteOJs[ref.OJ]; !ok {
		return nil, fmt.Errorf("%w: %q", domain.ErrUnsupportedJudge, ref.OJ)
	}
	return cfg.languages(ref.OJ), nil
}

func (a *Adapter) Submit(ctx context.Context, req domain.SubmitRequest) (string, error) {
	if err := a.ensureLogin(ctx); err != nil {
		return "", err
	}
	form := url.Values{
		"method":   {"0"}, // 0 = submit with VJudge's own bot account
		"language": {req.LanguageID},
		"open":     {"0"},
		"source":   {req.Source},
		"token":    {""},
	}
	path := problemPath(req.Problem)
	resp, err := a.web.PostForm(ctx, a.base+"/problem/submit/"+strings.TrimPrefix(path, "/problem/"), form, a.xhrHeaders(path))
	if err != nil {
		return "", err
	}
	return parseSubmitResponse(resp.Body)
}

func (a *Adapter) Verdict(ctx context.Context, runID string) (domain.Verdict, error) {
	resp, err := a.get(ctx, "/solution/data/"+url.PathEscape(runID), true)
	if err != nil {
		return domain.Verdict{}, err
	}
	if resp.Status == http.StatusNotFound {
		return domain.Verdict{}, fmt.Errorf("%w: run %s", domain.ErrNotFound, runID)
	}
	return parseSolution(resp.Body)
}

func problemPath(ref domain.ProblemRef) string {
	return "/problem/" + url.PathEscape(ref.OJ) + "-" + url.PathEscape(ref.ID)
}

func (a *Adapter) xhrHeaders(referer string) http.Header {
	return http.Header{
		"X-Requested-With": {"XMLHttpRequest"},
		"Accept":           {"application/json, text/javascript, */*; q=0.01"},
		"Origin":           {a.base},
		"Referer":          {a.base + referer},
	}
}

// get fetches a VJudge path. If VJudge bounces us to the login page, it logs
// in again and retries once.
func (a *Adapter) get(ctx context.Context, path string, xhr bool) (*webclient.Response, error) {
	var header http.Header
	if xhr {
		header = a.xhrHeaders("/problem")
	} else {
		header = http.Header{"Accept": {"text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8"}}
	}
	resp, err := a.web.Get(ctx, a.base+path, header)
	if err != nil {
		return nil, err
	}
	if !redirectedToLogin(resp) {
		return resp, nil
	}
	a.loggedIn.Store(false)
	if err := a.ensureLogin(ctx); err != nil {
		return nil, err
	}
	return a.web.Get(ctx, a.base+path, header)
}

func redirectedToLogin(resp *webclient.Response) bool {
	return resp.URL != nil && strings.Contains(resp.URL.RawQuery, "login=1")
}

// ensureLogin logs the bot account in once; concurrent callers wait for the
// same attempt.
func (a *Adapter) ensureLogin(ctx context.Context) error {
	if a.loggedIn.Load() {
		return nil
	}
	a.loginMu.Lock()
	defer a.loginMu.Unlock()
	if a.loggedIn.Load() {
		return nil
	}
	if !a.creds.Configured() {
		return fmt.Errorf("vjudge: %w: no account configured", domain.ErrJudgeAuth)
	}

	if ok, err := a.checkLogin(ctx); err != nil {
		return err
	} else if ok {
		a.loggedIn.Store(true)
		return nil
	}

	form := url.Values{"username": {a.creds.Username}, "password": {a.creds.Password}}
	if _, err := a.web.PostForm(ctx, a.base+"/user/login", form, a.xhrHeaders("/")); err != nil {
		return err
	}
	// VJudge answers the login POST with an empty body, so ask again.
	ok, err := a.checkLogin(ctx)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("vjudge: %w", domain.ErrJudgeAuth)
	}
	a.loggedIn.Store(true)
	return nil
}

func (a *Adapter) checkLogin(ctx context.Context) (bool, error) {
	resp, err := a.web.Get(ctx, a.base+"/user/checkLogInStatus", a.xhrHeaders("/"))
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(string(resp.Body)) == "true", nil
}

// config returns /util/cfg, cached for configTTL. A stale copy is kept if a
// refresh fails.
func (a *Adapter) config(ctx context.Context) (*siteConfig, error) {
	a.cfgMu.Lock()
	defer a.cfgMu.Unlock()
	if a.cfg != nil && time.Since(a.cfgAt) < configTTL {
		return a.cfg, nil
	}
	resp, err := a.web.Get(ctx, a.base+"/util/cfg", a.xhrHeaders("/"))
	if err == nil {
		var cfg *siteConfig
		if cfg, err = parseConfig(resp.Body); err == nil {
			a.cfg, a.cfgAt = cfg, time.Now()
			return cfg, nil
		}
	}
	if a.cfg != nil {
		return a.cfg, nil
	}
	if errors.Is(err, domain.ErrJudgeUnavailable) {
		return nil, err
	}
	return nil, fmt.Errorf("vjudge: %w: %v", domain.ErrJudgeUnavailable, err)
}
