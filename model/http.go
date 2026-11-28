package model

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// UserAgent is a browser-like UA; many judges reject Go's default one.
const UserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0 Safari/537.36"

// how long a judge is skipped after it fails (timeout / Cloudflare 5xx / bot challenge)
const siteCoolDown = 10 * time.Minute

// max time for one request to a judge handled by DoSite
const siteTimeout = 8 * time.Second

// cancelOnClose releases the request context once the caller closes the body
type cancelOnClose struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (c *cancelOnClose) Close() error {
	err := c.ReadCloser.Close()
	c.cancel()
	return err
}

var (
	siteDownMu    sync.Mutex
	siteDownUntil = map[string]time.Time{}
)

// SiteDown reports whether requests to this judge are currently being skipped
func SiteDown(site string) bool {
	siteDownMu.Lock()
	defer siteDownMu.Unlock()
	return time.Now().Before(siteDownUntil[site])
}

func markSite(site string, down bool) {
	siteDownMu.Lock()
	defer siteDownMu.Unlock()
	if down {
		siteDownUntil[site] = time.Now().Add(siteCoolDown)
	} else {
		delete(siteDownUntil, site)
	}
}

// EmptyResponse is returned instead of nil so callers can always `defer response.Body.Close()`
func EmptyResponse(status int) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}}
}

// DoSite sends req with Client, marking the judge as down on network errors,
// 5xx answers, or a Cloudflare "Just a moment..." challenge (403/503 with cf-mitigated header).
// It never returns nil.
func DoSite(site string, req *http.Request) *http.Response {
	if SiteDown(site) {
		return EmptyResponse(http.StatusServiceUnavailable)
	}
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", UserAgent)
	}

	// a dead judge (e.g. Cloudflare 522) can hang for ~20s; give up sooner
	ctx, cancel := context.WithTimeout(req.Context(), siteTimeout)
	response, err := Client.Do(req.WithContext(ctx))
	if err != nil || response == nil {
		cancel()
		markSite(site, true)
		return EmptyResponse(http.StatusServiceUnavailable)
	}
	if response.StatusCode >= 500 || response.Header.Get("cf-mitigated") == "challenge" {
		io.Copy(io.Discard, response.Body)
		response.Body.Close()
		cancel()
		markSite(site, true)
		return EmptyResponse(http.StatusServiceUnavailable)
	}

	markSite(site, false)
	response.Body = &cancelOnClose{ReadCloser: response.Body, cancel: cancel}
	return response
}
