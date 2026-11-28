package toph

import (
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/nahidhasan98/ajudge/errorhandling"
)

// Verdict reads verdict, runtime and memory from Toph's submission page (https://toph.co/s/{id}).
// Caller must be logged in (Login()) since we can only see our own submission details.
func Verdict(vid string) (verdict, runtime, memory string) {
	defer errorhandling.Recovery()

	response := GETRequest("https://toph.co/s/" + vid)
	defer response.Body.Close()

	document, err := goquery.NewDocumentFromReader(response.Body)
	errorhandling.Check(err)
	if err != nil {
		return
	}

	verdict = strings.Join(strings.Fields(document.Find(".submview__title .label").First().Text()), " ")

	stats := document.Find(".submview__stats .submview__stat .text")
	runtime = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(stats.Eq(0).Text()), "CPU"))
	memory = strings.TrimSpace(stats.Eq(1).Text())

	// older layout: plain table cells
	if verdict == "" {
		var cells []string
		document.Find("td").Each(func(_ int, s *goquery.Selection) {
			cells = append(cells, strings.TrimSpace(s.Text()))
		})
		if len(cells) >= 8 {
			verdict, runtime, memory = cells[5], cells[6], cells[7]
		}
	}
	return
}
