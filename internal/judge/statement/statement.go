// Package statement turns third-party problem statements into safe HTML.
// Statements come from other sites, so everything goes through Sanitize
// before it reaches a browser.
package statement

import (
	"html"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/gomarkdown/markdown"
	"github.com/microcosm-cc/bluemonday"
)

var policy = func() *bluemonday.Policy {
	p := bluemonday.UGCPolicy()
	p.AllowAttrs("class").Globally()
	p.AllowAttrs("align", "colspan", "rowspan").OnElements("td", "th")
	p.AllowElements("center", "font")
	p.AllowURLSchemes("http", "https")
	p.RequireNoReferrerOnLinks(true)
	p.AddTargetBlankToFullyQualifiedLinks(true)
	return p
}()

// Sanitize strips scripts, event handlers, styles and unsafe URLs.
func Sanitize(rawHTML string) string {
	return strings.TrimSpace(policy.Sanitize(rawHTML))
}

// MarkdownToHTML renders markdown (used by CodeChef and others via VJudge).
// Math stays as $...$ text for the frontend to render.
func MarkdownToHTML(md string) string {
	return string(markdown.ToHTML([]byte(md), nil, nil))
}

// KatexToTeX replaces pre-rendered KaTeX markup with its TeX source wrapped
// in $...$ (or $$...$$ for display math), so the frontend renders it once.
func KatexToTeX(sel *goquery.Selection) {
	sel.Find(".katex-display").Each(func(_ int, s *goquery.Selection) {
		tex := s.Find("annotation").First().Text()
		s.ReplaceWithHtml(`<span class="math-display">$$` + html.EscapeString(tex) + `$$</span>`)
	})
	sel.Find(".katex").Each(func(_ int, s *goquery.Selection) {
		tex := s.Find("annotation").First().Text()
		s.ReplaceWithHtml(`<span class="math-inline">$` + html.EscapeString(tex) + `$</span>`)
	})
}

var blankLines = regexp.MustCompile(`\r\n?`)

// PreText returns the text of a <pre> sample with normalized newlines.
func PreText(s *goquery.Selection) string {
	return strings.TrimRight(blankLines.ReplaceAllString(s.Text(), "\n"), "\n") + "\n"
}
