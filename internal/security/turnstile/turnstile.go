// Package turnstile checks Cloudflare Turnstile tokens, the "are you human"
// widget on the sign-up form. It is optional: without a secret the server
// relies on the honeypot field and rate limits alone.
package turnstile

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/nahidhasan98/ajudge/internal/domain"
)

// DefaultEndpoint is Cloudflare's verification API.
const DefaultEndpoint = "https://challenges.cloudflare.com/turnstile/v0/siteverify"

// Verifier checks tokens against the Turnstile API.
type Verifier struct {
	secret   string
	endpoint string
	http     *http.Client
}

func New(secret string) *Verifier {
	return &Verifier{secret: secret, endpoint: DefaultEndpoint, http: &http.Client{Timeout: 10 * time.Second}}
}

// Verify accepts a token the widget produced for this visitor. A missing or
// rejected token is ErrInvalidInput; Cloudflare being unreachable is an
// ordinary error, so the request fails as a server problem.
func (v *Verifier) Verify(ctx context.Context, token, remoteIP string) error {
	if strings.TrimSpace(token) == "" {
		return fmt.Errorf("%w: complete the human check", domain.ErrInvalidInput)
	}
	form := url.Values{"secret": {v.secret}, "response": {token}}
	if remoteIP != "" {
		form.Set("remoteip", remoteIP)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, v.endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := v.http.Do(req)
	if err != nil {
		return fmt.Errorf("turnstile: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("turnstile: status %d", res.StatusCode)
	}
	var out struct {
		Success    bool     `json:"success"`
		ErrorCodes []string `json:"error-codes"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return fmt.Errorf("turnstile: %w", err)
	}
	if !out.Success {
		return fmt.Errorf("%w: the human check failed; try it again", domain.ErrInvalidInput)
	}
	return nil
}
