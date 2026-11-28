package vjudge

import (
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/nahidhasan98/ajudge/errorhandling"
	"github.com/nahidhasan98/ajudge/model"
	"github.com/nahidhasan98/ajudge/vault"
)

// isLoggedIn asks VJudge whether the current cookie session is logged in
func isLoggedIn() bool {
	response, err := rawGET("https://vjudge.net/user/checkLogInStatus")
	if err != nil {
		errorhandling.Check(err)
		return false
	}
	defer response.Body.Close()

	body, _ := io.ReadAll(response.Body)
	return strings.TrimSpace(string(body)) == "true"
}

// Login function for login to VJ
func Login() string {
	defer errorhandling.Recovery() //for panic() error Recovery

	if isLoggedIn() {
		return "success"
	}

	postData := url.Values{
		"username": {vault.VJudgeUsername},
		"password": {vault.VJudgePassword},
	}

	req, err := http.NewRequest("POST", "https://vjudge.net/user/login", strings.NewReader(postData.Encode()))
	errorhandling.Check(err)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.Header.Set("Origin", "https://vjudge.net")
	req.Header.Set("Referer", "https://vjudge.net/")

	response, err := model.Client.Do(req)
	if err != nil {
		errorhandling.Check(err)
		return "failed"
	}
	io.Copy(io.Discard, response.Body)
	response.Body.Close()

	// VJudge used to reply "success"; now it replies with an empty body.
	// So we verify the session directly instead of relying on the body text.
	if isLoggedIn() {
		return "success"
	}
	return "failed"
}
