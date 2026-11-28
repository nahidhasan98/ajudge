package vjudge

import (
	"io"
	"net/http"
	"strings"

	"github.com/nahidhasan98/ajudge/errorhandling"
	"github.com/nahidhasan98/ajudge/model"
)

// UserAgent sent with every request to VJudge (requests without a browser-like UA are often rejected)
const UserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0 Safari/537.36"

func rawGET(apiURL string) (*http.Response, error) {
	req, err := http.NewRequest("GET", apiURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,application/json;q=0.8,*/*;q=0.7")
	if strings.Contains(apiURL, "/data") { // json endpoints (solution/data, status/data, problem/data) reject non-XHR crawlers
		req.Header.Set("X-Requested-With", "XMLHttpRequest")
		req.Header.Set("Referer", "https://vjudge.net/status")
	}

	return model.Client.Do(req)
}

// redirectedToLogin reports whether VJudge bounced the request to its login page
// (it now does this for problem pages when not logged in)
func redirectedToLogin(response *http.Response) bool {
	return response != nil && response.Request != nil && strings.Contains(response.Request.URL.RawQuery, "login=1")
}

// GETRequest function for http GET request.
// If VJudge asks for login, it logs in and retries once.
func GETRequest(apiURL string) *http.Response {
	defer errorhandling.Recovery() //for panic() error Recovery

	response, err := rawGET(apiURL)
	errorhandling.Check(err)

	if err == nil && redirectedToLogin(response) {
		io.Copy(io.Discard, response.Body)
		response.Body.Close()

		Login()
		response, err = rawGET(apiURL)
		errorhandling.Check(err)
	}

	if response == nil { // never hand a nil response to callers (they defer Body.Close())
		response = &http.Response{StatusCode: http.StatusBadGateway, Body: io.NopCloser(strings.NewReader(""))}
	}

	return response
}

// SetPostHeaders adds the headers VJudge expects on its XHR POST endpoints
func SetPostHeaders(req *http.Request) {
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.Header.Set("Origin", "https://vjudge.net")
	req.Header.Set("Referer", "https://vjudge.net/status")
}
