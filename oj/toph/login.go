package toph

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/nahidhasan98/ajudge/errorhandling"
	"github.com/nahidhasan98/ajudge/model"
	"github.com/nahidhasan98/ajudge/vault"
)

// isLoggedIn checks the page header for a link to our own profile
func isLoggedIn(document *goquery.Document) bool {
	return document.Find("a[href='/u/"+vault.TophUsername+"']").Length() > 0
}

// Login function for login to Toph
func Login() string {
	defer errorhandling.Recovery() //for panic() error Recovery

	response := GETRequest("https://toph.co")
	defer response.Body.Close()

	document, err := goquery.NewDocumentFromReader(response.Body)
	errorhandling.Check(err)

	//getting for later usesage (for submit)
	getToken(document)

	if isLoggedIn(document) {
		return "success"
	}

	postData := url.Values{
		"handle":   {vault.TophUsername},
		"password": {vault.TophPassword},
	}

	req, err := http.NewRequest("POST", "https://toph.co/login", strings.NewReader(postData.Encode()))
	errorhandling.Check(err)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
	req.Header.Set("User-Agent", UserAgent)
	response2, err := model.Client.Do(req) //redirects to home page after login
	if err != nil {
		errorhandling.Check(err)
		return "failed"
	}
	defer response2.Body.Close()

	document, err = goquery.NewDocumentFromReader(response2.Body)
	errorhandling.Check(err)

	getToken(document)

	if isLoggedIn(document) {
		return "success"
	}
	return "failed"
}

// the page has `toph.options.tokenId` (usage) before `tokenId:"..."` (value), so match the value form only
var tokenRegex = regexp.MustCompile(`tokenId:\s*"([A-Za-z0-9]+)"`)

func getToken(document *goquery.Document) {
	m := tokenRegex.FindStringSubmatch(document.Find("script").Text())
	if len(m) == 2 {
		tokenID = "Token " + m[1]
	}
}
