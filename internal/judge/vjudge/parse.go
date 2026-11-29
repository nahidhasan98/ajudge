package vjudge

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/nahidhasan98/ajudge/internal/domain"
	"github.com/nahidhasan98/ajudge/internal/judge/statement"
)

// Everything in this file is a pure function over a response body, so it is
// tested against saved pages in testdata/.

// siteConfig is /util/cfg: the live list of origin judges and their languages.
type siteConfig struct {
	CDNBaseURL string `json:"cdnBaseUrl"`
	RemoteOJs  map[string]struct {
		Name      string            `json:"name"`
		Languages map[string]string `json:"languages"`
		IsAlive   bool              `json:"isAlive"`
	} `json:"remoteOJs"`
}

func parseConfig(body []byte) (*siteConfig, error) {
	var cfg siteConfig
	if err := json.Unmarshal(body, &cfg); err != nil {
		return nil, fmt.Errorf("vjudge: parsing config: %w", err)
	}
	if len(cfg.RemoteOJs) == 0 {
		return nil, fmt.Errorf("vjudge: config has no judges")
	}
	return &cfg, nil
}

func (c *siteConfig) aliveOJs() []string {
	var out []string
	for name, oj := range c.RemoteOJs {
		if oj.IsAlive {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

func (c *siteConfig) languages(oj string) []domain.Language {
	var out []domain.Language
	for id, name := range c.RemoteOJs[oj].Languages {
		out = append(out, domain.Language{ID: id, Name: name})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func parseSearch(body []byte) ([]domain.ProblemSummary, error) {
	var res struct {
		Data []struct {
			OJ    string `json:"originOJ"`
			Prob  string `json:"originProb"`
			Title string `json:"title"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return nil, fmt.Errorf("vjudge: parsing search: %w", err)
	}
	out := make([]domain.ProblemSummary, 0, len(res.Data))
	for _, d := range res.Data {
		out = append(out, domain.ProblemSummary{
			Ref:   domain.ProblemRef{OJ: d.OJ, ID: d.Prob},
			Title: strings.TrimSpace(d.Title),
		})
	}
	return out, nil
}

// problemData is the JSON VJudge embeds in <textarea name="dataJson">.
type problemData struct {
	Properties []struct {
		Title   string `json:"title"`
		Content string `json:"content"`
	} `json:"properties"`
	SubmitMethods []bool `json:"submitMethods"` // [bot account, my account, archive]
	DescBriefs    []struct {
		Key          int64 `json:"key"`
		Version      int64 `json:"version"`
		MainOfficial bool  `json:"mainOfficial"`
	} `json:"descBriefs"`
}

type problemPage struct {
	Title string
	Data  problemData
}

// parseProblemPage returns ok=false when the page has no problem (unknown id).
func parseProblemPage(body []byte) (page problemPage, ok bool, err error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return page, false, fmt.Errorf("vjudge: parsing problem page: %w", err)
	}
	page.Title = strings.TrimSpace(doc.Find("#prob-title h2").First().Text())
	raw := doc.Find("textarea[name='dataJson']").Text()
	if page.Title == "" || raw == "" {
		return page, false, nil
	}
	if err := json.Unmarshal([]byte(raw), &page.Data); err != nil {
		return page, false, fmt.Errorf("vjudge: parsing dataJson: %w", err)
	}
	return page, true, nil
}

func (d problemData) limits() domain.Limits {
	var l domain.Limits
	for _, p := range d.Properties {
		switch strings.ToLower(strings.ReplaceAll(strings.TrimSpace(p.Title), " ", "_")) {
		case "time_limit", "case_time_limit":
			if l.Time == "" {
				l.Time = p.Content
			}
		case "mem_limit", "memory_limit":
			l.Memory = p.Content
		case "code_length_limit", "source_limit", "code_length":
			l.Source = p.Content
		}
	}
	return l
}

func (d problemData) botSubmitAllowed() bool {
	return len(d.SubmitMethods) > 0 && d.SubmitMethods[0]
}

// descriptionPath picks the main official statement, else the first one.
func (d problemData) descriptionPath() (string, bool) {
	if len(d.DescBriefs) == 0 {
		return "", false
	}
	chosen := d.DescBriefs[0]
	for _, b := range d.DescBriefs {
		if b.MainOfficial {
			chosen = b
			break
		}
	}
	return fmt.Sprintf("/problem/description/%d?%d", chosen.Key, chosen.Version), true
}

// parseDescription turns the statement JSON into sanitized sections and
// pulls sample tables out into Samples.
func parseDescription(body []byte, cdnBase string) ([]domain.Section, []domain.Sample, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return nil, nil, fmt.Errorf("vjudge: parsing description: %w", err)
	}
	var desc struct {
		Sections []struct {
			Title string `json:"title"`
			Value struct {
				Format  string `json:"format"`
				Content string `json:"content"`
			} `json:"value"`
		} `json:"sections"`
	}
	if err := json.Unmarshal([]byte(doc.Find("textarea").First().Text()), &desc); err != nil {
		return nil, nil, fmt.Errorf("vjudge: parsing description json: %w", err)
	}

	cdn := strings.TrimSuffix(cdnBase, "/")
	if cdn == "" {
		cdn = "https://cdn.vjudge.net.cn"
	}

	var sections []domain.Section
	var samples []domain.Sample
	for _, s := range desc.Sections {
		content := s.Value.Content
		if strings.EqualFold(s.Value.Format, "MD") || strings.EqualFold(s.Value.Format, "MARKDOWN") {
			content = statement.MarkdownToHTML(content)
		}
		content = strings.ReplaceAll(content, "CDN_BASE_URL/", cdn+"/")
		content = strings.ReplaceAll(content, "CDN_BASE_URL", cdn)

		rest, found := extractSamples(content)
		samples = append(samples, found...)
		if strings.TrimSpace(rest) == "" {
			continue
		}
		sections = append(sections, domain.Section{
			Title: strings.TrimSpace(s.Title),
			HTML:  statement.Sanitize(rest),
		})
	}
	return sections, samples, nil
}

// extractSamples removes <table class="vjudge_sample"> blocks and returns
// their input/output pairs.
func extractSamples(content string) (string, []domain.Sample) {
	if !strings.Contains(content, "vjudge_sample") {
		return content, nil
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader("<div id=\"root\">" + content + "</div>"))
	if err != nil {
		return content, nil
	}
	var samples []domain.Sample
	doc.Find("table.vjudge_sample").Each(func(_ int, table *goquery.Selection) {
		table.Find("tbody tr").Each(func(_ int, tr *goquery.Selection) {
			cells := tr.Find("td")
			if cells.Length() < 2 {
				return
			}
			samples = append(samples, domain.Sample{
				Input:  statement.PreText(cells.Eq(0)),
				Output: statement.PreText(cells.Eq(1)),
			})
		})
		table.Remove()
	})
	rest, _ := doc.Find("#root").Html()
	return rest, samples
}

// parseSubmitResponse reads {"runId": 123} or {"error": ...}.
func parseSubmitResponse(body []byte) (string, error) {
	var res struct {
		RunID     int64           `json:"runId"`
		Error     json.RawMessage `json:"error"`
		Challenge bool            `json:"challenge"`
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return "", fmt.Errorf("vjudge: parsing submit response: %w", err)
	}
	if res.RunID != 0 {
		return strconv.FormatInt(res.RunID, 10), nil
	}
	key, text := submitError(res.Error)
	switch {
	case key == "submit_method_not_allowed":
		return "", domain.ErrSubmitNotAllowed
	case text != "":
		return "", &domain.SubmitRejectedError{Reason: text}
	case res.Challenge:
		return "", &domain.SubmitRejectedError{Reason: "VJudge asked for a captcha. Please try again later."}
	default:
		return "", &domain.SubmitRejectedError{Reason: "VJudge did not accept the submission. Please try again."}
	}
}

var submitErrorTexts = map[string]string{
	"illegal_language": "This language is not accepted for this problem.",
	"too_frequent":     "Submitting too often. Please wait a little and try again.",
	"source_too_short": "Source code is too short.",
	"source_too_long":  "Source code is too long.",
}

// submitError handles both the old plain-string error and the current
// {"i18nKey": "submit.error.xxx"} form. It returns the short key and a
// readable message.
func submitError(raw json.RawMessage) (key, text string) {
	if len(raw) == 0 || string(raw) == "null" {
		return "", ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return "", strings.TrimSpace(s)
	}
	var obj struct {
		I18nKey string `json:"i18nKey"`
	}
	if json.Unmarshal(raw, &obj) != nil || obj.I18nKey == "" {
		return "", "VJudge rejected the submission."
	}
	key = obj.I18nKey[strings.LastIndex(obj.I18nKey, ".")+1:]
	if t, ok := submitErrorTexts[key]; ok {
		return key, t
	}
	return key, "VJudge rejected the submission (" + strings.ReplaceAll(key, "_", " ") + ")."
}

// parseSolution reads /solution/data/{runId}.
func parseSolution(body []byte) (domain.Verdict, error) {
	var res struct {
		Status          string `json:"status"`
		StatusCanonical string `json:"statusCanonical"`
		StatusType      int    `json:"statusType"` // 0 accepted, 1 rejected, 2 pending
		Processing      bool   `json:"processing"`
		Runtime         *int   `json:"runtime"`
		Memory          *int   `json:"memory"`
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return domain.Verdict{}, fmt.Errorf("vjudge: parsing solution: %w", err)
	}

	status := domain.NormalizeVerdict(res.StatusCanonical)
	if status == domain.StatusOther || status == domain.StatusQueued {
		status = domain.NormalizeVerdict(res.Status)
	}
	if (res.Processing || res.StatusType == 2) && status.Final() {
		status = domain.StatusRunning
	}

	v := domain.Verdict{Status: status, Text: strings.TrimSpace(res.Status), Progress: domain.ParseProgress(res.Status)}
	if status.Final() {
		zero := 0
		v.TimeMS, v.MemoryKB = res.Runtime, res.Memory
		if v.TimeMS == nil && v.MemoryKB != nil { // VJudge omits a 0 ms runtime
			v.TimeMS = &zero
		}
	}
	return v, nil
}
