package toph

import (
	"net/http"

	"github.com/nahidhasan98/ajudge/errorhandling"
	"github.com/nahidhasan98/ajudge/model"
)

var tokenID = ""

// UserAgent sent with every request to Toph
const UserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0 Safari/537.36"

// GETRequest function for http GET request
func GETRequest(apiURL string) *http.Response {
	defer errorhandling.Recovery() //for panic() error Recovery

	req, err := http.NewRequest("GET", apiURL, nil)
	errorhandling.Check(err)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("User-Agent", UserAgent)

	response, err := client().Do(req)
	errorhandling.Check(err)

	return response
}

func client() *http.Client { return model.Client }
