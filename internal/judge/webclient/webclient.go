// Package webclient is the HTTP client every judge adapter uses. Each adapter
// gets its own instance, so cookies (login sessions), rate limits and the
// circuit breaker are kept per judge.
package webclient

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/nahidhasan98/ajudge/internal/domain"
	"golang.org/x/time/rate"
)

// DefaultUserAgent looks like a normal browser; several judges reject other agents.
const DefaultUserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0 Safari/537.36"

const maxBodyBytes = 16 << 20 // 16 MiB is far above any real statement page

// Options configures a Client.
type Options struct {
	Name            string        // judge name, used in errors
	Timeout         time.Duration // per request
	RatePerSecond   float64
	Burst           int
	UserAgent       string
	FailThreshold   int           // consecutive failures before the breaker opens
	BreakerCooldown time.Duration // how long the breaker stays open
}

// Response is a fully read HTTP response.
type Response struct {
	Status int
	Header http.Header
	URL    *url.URL // final URL after redirects
	Body   []byte
}

// Client sends rate-limited requests with a cookie jar and a circuit breaker.
type Client struct {
	name    string
	http    *http.Client
	limiter *rate.Limiter
	ua      string
	breaker *breaker
}

// New creates a Client with an empty cookie jar.
func New(o Options) *Client {
	if o.Timeout <= 0 {
		o.Timeout = 20 * time.Second
	}
	if o.RatePerSecond <= 0 {
		o.RatePerSecond = 4
	}
	if o.Burst <= 0 {
		o.Burst = 8
	}
	if o.UserAgent == "" {
		o.UserAgent = DefaultUserAgent
	}
	if o.FailThreshold <= 0 {
		o.FailThreshold = 3
	}
	if o.BreakerCooldown <= 0 {
		o.BreakerCooldown = time.Minute
	}
	jar, _ := cookiejar.New(nil) // never fails without options
	return &Client{
		name:    o.Name,
		http:    &http.Client{Jar: jar, Timeout: o.Timeout},
		limiter: rate.NewLimiter(rate.Limit(o.RatePerSecond), o.Burst),
		ua:      o.UserAgent,
		breaker: &breaker{threshold: o.FailThreshold, cooldown: o.BreakerCooldown},
	}
}

// Get fetches rawURL with optional extra headers.
func (c *Client) Get(ctx context.Context, rawURL string, header http.Header) (*Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	return c.Do(req, header)
}

// PostForm sends an urlencoded form.
func (c *Client) PostForm(ctx context.Context, rawURL string, form url.Values, header http.Header) (*Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
	return c.Do(req, header)
}

// Do sends req and reads the whole body. Network errors, 5xx responses and
// bot challenges count against the circuit breaker and come back as
// domain.ErrJudgeUnavailable.
func (c *Client) Do(req *http.Request, header http.Header) (*Response, error) {
	if !c.breaker.allow() {
		return nil, fmt.Errorf("%s: %w (cooling down after repeated failures)", c.name, domain.ErrJudgeUnavailable)
	}
	if err := c.limiter.Wait(req.Context()); err != nil {
		return nil, err
	}
	for k, vs := range header {
		for _, v := range vs {
			req.Header.Add(k, v)
		}
	}
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", c.ua)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		if ctxErr := req.Context().Err(); ctxErr != nil {
			return nil, ctxErr // the caller gave up; not the judge's fault
		}
		c.breaker.failure()
		return nil, fmt.Errorf("%s: %w: %v", c.name, domain.ErrJudgeUnavailable, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, err
		}
		c.breaker.failure()
		return nil, fmt.Errorf("%s: %w: reading body: %v", c.name, domain.ErrJudgeUnavailable, err)
	}

	if resp.StatusCode >= 500 || resp.Header.Get("cf-mitigated") == "challenge" {
		c.breaker.failure()
		return nil, fmt.Errorf("%s: %w: status %d", c.name, domain.ErrJudgeUnavailable, resp.StatusCode)
	}
	c.breaker.success()

	return &Response{Status: resp.StatusCode, Header: resp.Header, URL: resp.Request.URL, Body: body}, nil
}

// breaker opens after `threshold` consecutive failures and lets one request
// through again once `cooldown` has passed.
type breaker struct {
	mu        sync.Mutex
	threshold int
	cooldown  time.Duration
	failures  int
	openUntil time.Time
}

func (b *breaker) allow() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return time.Now().After(b.openUntil)
}

func (b *breaker) failure() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.failures++
	if b.failures >= b.threshold {
		b.openUntil = time.Now().Add(b.cooldown)
		b.failures = 0
	}
}

func (b *breaker) success() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.failures = 0
}
