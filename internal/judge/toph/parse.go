package toph

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/nahidhasan98/ajudge/internal/domain"
	"github.com/nahidhasan98/ajudge/internal/judge/statement"
)

// Pure parsers over Toph responses, tested against testdata/.

func parseSearch(body []byte) ([]domain.ProblemSummary, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("toph: parsing search: %w", err)
	}
	var out []domain.ProblemSummary
	doc.Find("a.minilist__item[href^='/p/']").Each(func(_ int, a *goquery.Selection) {
		href, _ := a.Attr("href")
		slug := strings.TrimPrefix(href, "/p/")
		title := strings.TrimSpace(a.Find("span.fs-1").First().Text())
		if slug == "" || title == "" || strings.Contains(slug, "/") {
			return
		}
		out = append(out, domain.ProblemSummary{Ref: domain.ProblemRef{OJ: ojName, ID: slug}, Title: title})
	})
	return out, nil
}

type problemPage struct {
	Problem   domain.Problem
	ProblemID string // Toph's internal id, needed for languages and submit
}

// parseProblem reads https://toph.co/p/{slug}. ok=false means no such problem.
func parseProblem(body []byte, slug string) (page problemPage, ok bool, err error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return page, false, fmt.Errorf("toph: parsing problem: %w", err)
	}
	title := strings.TrimSpace(doc.Find(".pview__head .artifact h1").First().Text())
	if title == "" {
		return page, false, nil
	}

	p := domain.Problem{
		Ref:           domain.ProblemRef{OJ: ojName, ID: slug},
		Title:         title,
		SubmitAllowed: true,
	}
	doc.Find(".pview__limit .text").Each(func(_ int, s *goquery.Selection) {
		t := strings.Join(strings.Fields(s.Text()), " ")
		switch {
		case strings.HasPrefix(t, "CPU"):
			p.Limits.Time = strings.TrimSpace(strings.TrimPrefix(t, "CPU"))
		case strings.HasPrefix(t, "Memory"):
			p.Limits.Memory = strings.TrimSpace(strings.TrimPrefix(t, "Memory"))
		}
	})

	body0 := doc.Find(".panel__body .artifact").First()
	statement.KatexToTeX(body0)

	body0.Find(".pview__sample").Each(func(_ int, s *goquery.Selection) {
		var in, out string
		s.Find(".pview__samplecell").Each(func(_ int, cell *goquery.Selection) {
			label := strings.ToLower(strings.TrimSpace(cell.Find(".pview__samplelabel").Text()))
			text := statement.PreText(cell.Find("pre").First())
			if strings.HasPrefix(label, "input") {
				in = text
			} else if strings.HasPrefix(label, "output") {
				out = text
			}
		})
		p.Samples = append(p.Samples, domain.Sample{Input: in, Output: out})
		s.Remove()
	})

	p.Sections = splitSections(body0)

	id := ""
	if v, ok := doc.Find("aside[data-codepanel-problemid]").First().Attr("data-codepanel-problemid"); ok {
		id = v
	} else if href, ok := doc.Find("a[href^='/submissions/filter?problem=']").First().Attr("href"); ok {
		id = strings.TrimPrefix(href, "/submissions/filter?problem=")
	}
	return problemPage{Problem: p, ProblemID: id}, true, nil
}

// splitSections walks the statement and starts a new section at every
// .pview__sectionhead. Text before the first heading becomes the untitled
// first section. Sections left empty (like "Example" after removing samples)
// are dropped.
func splitSections(root *goquery.Selection) []domain.Section {
	var sections []domain.Section
	cur := domain.Section{}
	var buf strings.Builder
	flush := func() {
		if html := statement.Sanitize(buf.String()); html != "" {
			cur.HTML = html
			sections = append(sections, cur)
		}
		buf.Reset()
	}
	root.Contents().Each(func(_ int, n *goquery.Selection) {
		if n.HasClass("pview__sectionhead") {
			flush()
			cur = domain.Section{Title: strings.TrimSpace(n.Text())}
			return
		}
		if h, err := goquery.OuterHtml(n); err == nil {
			buf.WriteString(h)
		}
	})
	flush()
	return sections
}

type language struct {
	ID              string   `json:"id"`
	Label           string   `json:"label"`
	Exts            []string `json:"exts"`
	InitialFilename string   `json:"initialFilename"`
	Enabled         bool     `json:"enabled"`
	Discontinued    bool     `json:"discontinued"`
}

func parseLanguages(body []byte) ([]language, error) {
	var all []language
	if err := json.Unmarshal(body, &all); err != nil {
		return nil, fmt.Errorf("toph: parsing languages: %w", err)
	}
	usable := all[:0]
	for _, l := range all {
		if l.Enabled && !l.Discontinued {
			usable = append(usable, l)
		}
	}
	return usable, nil
}

// filename is the file name Toph expects for a language.
func (l language) filename() string {
	if l.InitialFilename != "" {
		return l.InitialFilename
	}
	if len(l.Exts) > 0 {
		return "solution" + l.Exts[0]
	}
	return "solution.txt"
}

var tokenRe = regexp.MustCompile(`tokenId:\s*"([A-Za-z0-9]+)"`)

// parseSession returns the API token and whether the page shows us logged in.
func parseSession(body []byte, username string) (token string, loggedIn bool) {
	if m := tokenRe.FindSubmatch(body); m != nil {
		token = string(m[1])
	}
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return token, false
	}
	loggedIn = doc.Find(`a[href="/u/`+username+`"]`).Length() > 0
	return token, loggedIn
}

func parseSubmitResponse(status int, body []byte) (string, error) {
	var res struct {
		PrettyID int64  `json:"prettyId"`
		Message  string `json:"message"`
		Error    string `json:"error"`
	}
	_ = json.Unmarshal(body, &res)
	if status < 300 && res.PrettyID != 0 {
		return strconv.FormatInt(res.PrettyID, 10), nil
	}
	reason := strings.TrimSpace(res.Message + " " + res.Error)
	if reason == "" {
		reason = fmt.Sprintf("Toph did not accept the submission (status %d).", status)
	}
	return "", &domain.SubmitRejectedError{Reason: reason}
}

// parseVerdict reads https://toph.co/s/{id}.
func parseVerdict(body []byte) (domain.Verdict, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return domain.Verdict{}, fmt.Errorf("toph: parsing verdict: %w", err)
	}
	text := strings.Join(strings.Fields(doc.Find(".submview__title .label").First().Text()), " ")
	stats := doc.Find(".submview__stats .submview__stat .text")
	runtime := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(stats.Eq(0).Text()), "CPU"))
	memory := strings.TrimSpace(stats.Eq(1).Text())

	if text == "" {
		return domain.Verdict{}, fmt.Errorf("%w: toph submission page has no verdict", domain.ErrNotFound)
	}
	v := domain.Verdict{Status: domain.NormalizeVerdict(text), Text: text, Progress: domain.ParseProgress(text)}
	if v.Status.Final() {
		v.TimeMS = parseDurationMS(runtime)
		v.MemoryKB = parseMemoryKB(memory)
	}
	return v, nil
}

var numUnitRe = regexp.MustCompile(`(?i)([\d.]+)\s*([a-z]*)`)

// parseDurationMS handles "0.001s", "12ms", "1s".
func parseDurationMS(s string) *int {
	m := numUnitRe.FindStringSubmatch(s)
	if m == nil {
		return nil
	}
	f, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		return nil
	}
	if strings.ToLower(m[2]) != "ms" {
		f *= 1000
	}
	ms := int(f + 0.5)
	return &ms
}

// parseMemoryKB handles "1.2 MB", "512 kB", "1024 KB", "2 GB".
func parseMemoryKB(s string) *int {
	m := numUnitRe.FindStringSubmatch(s)
	if m == nil {
		return nil
	}
	f, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		return nil
	}
	switch strings.ToLower(m[2]) {
	case "mb", "mib":
		f *= 1024
	case "gb", "gib":
		f *= 1024 * 1024
	case "b":
		f /= 1024
	}
	kb := int(f + 0.5)
	return &kb
}
