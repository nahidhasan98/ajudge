// Package toph is the adapter for toph.co, used directly with our own account.
package toph

import (
	"bytes"
	"context"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strings"
	"sync"

	"github.com/nahidhasan98/ajudge/internal/domain"
	"github.com/nahidhasan98/ajudge/internal/judge"
	"github.com/nahidhasan98/ajudge/internal/judge/webclient"
)

const (
	defaultBaseURL = "https://toph.co"
	ojName         = "Toph"
)

// Adapter implements judge.Judge for Toph.
type Adapter struct {
	base  string
	web   *webclient.Client
	creds judge.Credentials

	loginMu sync.Mutex
	token   string // API token; empty until logged in

	problemIDs sync.Map // slug -> Toph internal problem id
}

var _ judge.Judge = (*Adapter)(nil)

// New creates the adapter; baseURL is empty in production.
func New(web *webclient.Client, creds judge.Credentials, baseURL string) *Adapter {
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	return &Adapter{base: strings.TrimSuffix(baseURL, "/"), web: web, creds: creds}
}

func (a *Adapter) Name() string { return ojName }

func (a *Adapter) OJs(context.Context) ([]string, error) { return []string{ojName}, nil }

func (a *Adapter) Search(ctx context.Context, q domain.SearchQuery) ([]domain.ProblemSummary, error) {
	if q.OJ != "" && q.OJ != ojName {
		return nil, nil
	}
	resp, err := a.web.Get(ctx, a.base+"/search?type=problems&q="+url.QueryEscape(strings.TrimSpace(q.Text)), nil)
	if err != nil {
		return nil, err
	}
	return parseSearch(resp.Body)
}

func (a *Adapter) Problem(ctx context.Context, ref domain.ProblemRef) (domain.Problem, error) {
	page, err := a.problemPage(ctx, ref.ID)
	if err != nil {
		return domain.Problem{}, err
	}
	return page.Problem, nil
}

func (a *Adapter) problemPage(ctx context.Context, slug string) (problemPage, error) {
	path := "/p/" + url.PathEscape(slug)
	resp, err := a.web.Get(ctx, a.base+path, nil)
	if err != nil {
		return problemPage{}, err
	}
	if resp.Status == http.StatusNotFound {
		return problemPage{}, fmt.Errorf("%w: Toph-%s", domain.ErrNotFound, slug)
	}
	page, ok, err := parseProblem(resp.Body, slug)
	if err != nil {
		return problemPage{}, err
	}
	if !ok {
		return problemPage{}, fmt.Errorf("%w: Toph-%s", domain.ErrNotFound, slug)
	}
	page.Problem.OriginURL = a.base + path
	if page.ProblemID != "" {
		a.problemIDs.Store(slug, page.ProblemID)
	}
	return page, nil
}

// problemID resolves a slug to Toph's internal id, fetching the page once.
func (a *Adapter) problemID(ctx context.Context, slug string) (string, error) {
	if id, ok := a.problemIDs.Load(slug); ok {
		return id.(string), nil
	}
	page, err := a.problemPage(ctx, slug)
	if err != nil {
		return "", err
	}
	if page.ProblemID == "" {
		return "", fmt.Errorf("toph: %w: problem id not found on page", domain.ErrJudgeUnavailable)
	}
	return page.ProblemID, nil
}

func (a *Adapter) languages(ctx context.Context, slug string) ([]language, error) {
	id, err := a.problemID(ctx, slug)
	if err != nil {
		return nil, err
	}
	resp, err := a.authed(ctx, func(token string) (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.base+"/api/problems/"+id+"/languages", nil)
		if err == nil {
			req.Header.Set("Authorization", "Token "+token)
		}
		return req, err
	})
	if err != nil {
		return nil, err
	}
	return parseLanguages(resp.Body)
}

func (a *Adapter) Languages(ctx context.Context, ref domain.ProblemRef) ([]domain.Language, error) {
	langs, err := a.languages(ctx, ref.ID)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Language, 0, len(langs))
	for _, l := range langs {
		out = append(out, domain.Language{ID: l.ID, Name: l.Label})
	}
	return out, nil
}

func (a *Adapter) Submit(ctx context.Context, sub domain.SubmitRequest) (string, error) {
	langs, err := a.languages(ctx, sub.Problem.ID)
	if err != nil {
		return "", err
	}
	var lang *language
	for i := range langs {
		if langs[i].ID == sub.LanguageID {
			lang = &langs[i]
			break
		}
	}
	if lang == nil {
		return "", &domain.SubmitRejectedError{Reason: "This language is not accepted for this problem."}
	}
	id, err := a.problemID(ctx, sub.Problem.ID)
	if err != nil {
		return "", err
	}

	resp, err := a.authed(ctx, func(token string) (*http.Request, error) {
		body, contentType, err := multipartBody(sub.LanguageID, sub.Source, lang.filename())
		if err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.base+"/api/problems/"+id+"/submissions", body)
		if err == nil {
			req.Header.Set("Authorization", "Token "+token)
			req.Header.Set("Content-Type", contentType)
		}
		return req, err
	})
	if err != nil {
		return "", err
	}
	return parseSubmitResponse(resp.Status, resp.Body)
}

func (a *Adapter) Verdict(ctx context.Context, runID string) (domain.Verdict, error) {
	if _, err := a.ensureLogin(ctx); err != nil { // only our own submissions are visible
		return domain.Verdict{}, err
	}
	resp, err := a.web.Get(ctx, a.base+"/s/"+url.PathEscape(runID), nil)
	if err != nil {
		return domain.Verdict{}, err
	}
	if resp.Status == http.StatusNotFound {
		return domain.Verdict{}, fmt.Errorf("%w: run %s", domain.ErrNotFound, runID)
	}
	return parseVerdict(resp.Body)
}

// authed sends a token-authenticated API request, logging in again once if
// Toph answers 401.
func (a *Adapter) authed(ctx context.Context, build func(token string) (*http.Request, error)) (*webclient.Response, error) {
	for attempt := 0; ; attempt++ {
		token, err := a.ensureLogin(ctx)
		if err != nil {
			return nil, err
		}
		req, err := build(token)
		if err != nil {
			return nil, err
		}
		resp, err := a.web.Do(req, nil)
		if err != nil {
			return nil, err
		}
		if resp.Status != http.StatusUnauthorized || attempt > 0 {
			return resp, nil
		}
		a.forgetLogin(token)
	}
}

func (a *Adapter) forgetLogin(token string) {
	a.loginMu.Lock()
	if a.token == token {
		a.token = ""
	}
	a.loginMu.Unlock()
}

// ensureLogin returns the API token, logging in if needed. Concurrent
// callers share one attempt.
func (a *Adapter) ensureLogin(ctx context.Context) (string, error) {
	a.loginMu.Lock()
	defer a.loginMu.Unlock()
	if a.token != "" {
		return a.token, nil
	}
	if !a.creds.Configured() {
		return "", fmt.Errorf("toph: %w: no account configured", domain.ErrJudgeAuth)
	}

	home, err := a.web.Get(ctx, a.base+"/", nil)
	if err != nil {
		return "", err
	}
	if token, ok := parseSession(home.Body, a.creds.Username); ok && token != "" {
		a.token = token
		return token, nil
	}

	form := url.Values{"handle": {a.creds.Username}, "password": {a.creds.Password}}
	resp, err := a.web.PostForm(ctx, a.base+"/login", form, nil) // redirects to the home page
	if err != nil {
		return "", err
	}
	token, ok := parseSession(resp.Body, a.creds.Username)
	if !ok || token == "" {
		return "", fmt.Errorf("toph: %w", domain.ErrJudgeAuth)
	}
	a.token = token
	return token, nil
}

// multipartBody builds the form Toph's code panel sends.
func multipartBody(languageID, source, filename string) (*bytes.Buffer, string, error) {
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	if err := w.WriteField("languageId", languageID); err != nil {
		return nil, "", err
	}
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="source"; filename=%q`, filename))
	h.Set("Content-Type", "application/octet-stream")
	part, err := w.CreatePart(h)
	if err != nil {
		return nil, "", err
	}
	if _, err := part.Write([]byte(source)); err != nil {
		return nil, "", err
	}
	if err := w.Close(); err != nil {
		return nil, "", err
	}
	return &b, w.FormDataContentType(), nil
}
