package uri

import (
	"net/http"

	"github.com/nahidhasan98/ajudge/errorhandling"
	"github.com/nahidhasan98/ajudge/model"
)

var method, csrfToken, tokenFields, tokenUnlocked = "", "", "", ""

// GETRequest function for http GET request
func GETRequest(apiURL string) *http.Response {
	defer errorhandling.Recovery() //for panic() error Recovery

	req, err := http.NewRequest("GET", apiURL, nil)
	if err != nil {
		errorhandling.Check(err)
		return model.EmptyResponse(http.StatusBadRequest)
	}
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")

	//never nil; skips the site for a while if it is down
	return model.DoSite("URI", req)
}
