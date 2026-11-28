package toph

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/nahidhasan98/ajudge/errorhandling"
)

// Language is one entry of Toph's /api/problems/{id}/languages response
type Language struct {
	ID              string   `json:"id"`
	Label           string   `json:"label"`
	Exts            []string `json:"exts"`
	InitialFilename string   `json:"initialFilename"`
	Enabled         bool     `json:"enabled"`
	Discontinued    bool     `json:"discontinued"`
}

// ProblemID returns Toph's internal problem id for a problem slug (like "add-them-up")
func ProblemID(pNum string) string {
	if tokenID == "" { //the code panel (which carries the id) is only shown to logged in users
		Login()
	}

	response := GETRequest("https://toph.co/p/" + strings.TrimSpace(pNum))
	defer response.Body.Close()

	document, err := goquery.NewDocumentFromReader(response.Body)
	errorhandling.Check(err)
	if err != nil {
		return ""
	}

	aside := document.Find("aside[data-codepanel-problemid]").First()
	if id, ok := aside.Attr("data-codepanel-problemid"); ok {
		return id
	}
	// older markup: <aside id="codePanel{problemID}">
	id, _ := document.Find("aside").Attr("id")
	return strings.TrimPrefix(id, "codePanel")
}

// Languages returns the languages available for a Toph problem (needs a logged in token)
func Languages(probID string) []Language {
	defer errorhandling.Recovery()

	if probID == "" {
		return nil
	}
	if tokenID == "" {
		Login()
	}

	req, err := http.NewRequest("GET", "https://toph.co/api/problems/"+probID+"/languages", nil)
	errorhandling.Check(err)
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Authorization", tokenID)

	response, err := client().Do(req)
	if err != nil {
		errorhandling.Check(err)
		return nil
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)

	var all []Language
	json.Unmarshal(body, &all)

	var usable []Language
	for _, l := range all {
		if l.Enabled && !l.Discontinued {
			usable = append(usable, l)
		}
	}
	return usable
}

// submitFilename picks a filename Toph accepts for the given language id
func submitFilename(probID, languageID string) string {
	for _, l := range Languages(probID) {
		if l.ID != languageID {
			continue
		}
		if l.InitialFilename != "" {
			return l.InitialFilename
		}
		if len(l.Exts) > 0 {
			return "solution" + l.Exts[0]
		}
	}
	// fallback to the old static table
	if name := getSubmitableFilenameAndExtention(languageID); name != "" {
		return name
	}
	return "solution.txt"
}
