package vjudge

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nahidhasan98/ajudge/internal/domain"
	"github.com/nahidhasan98/ajudge/internal/judge"
	"github.com/nahidhasan98/ajudge/internal/judge/webclient"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestParseConfig(t *testing.T) {
	cfg, err := parseConfig(fixture(t, "cfg.json"))
	if err != nil {
		t.Fatal(err)
	}
	ojs := cfg.aliveOJs()
	if !contains(ojs, "HDU") || !contains(ojs, "AtCoder") {
		t.Fatalf("alive OJs missing HDU/AtCoder: %v", ojs)
	}
	if contains(ojs, "UVALive") {
		t.Fatal("UVALive is dead and must not be listed")
	}
	langs := cfg.languages("HDU")
	if len(langs) == 0 || langs[0].Name > langs[len(langs)-1].Name {
		t.Fatalf("languages not sorted: %v", langs)
	}
}

func TestParseSearch(t *testing.T) {
	items, err := parseSearch(fixture(t, "search.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(items) == 0 || items[0].Ref.OJ == "" || items[0].Ref.ID == "" || items[0].Title == "" {
		t.Fatalf("unexpected items: %+v", items)
	}
}

func TestParseProblemPage(t *testing.T) {
	page, ok, err := parseProblemPage(fixture(t, "problem_hdu1000.html"))
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if page.Title != "A + B Problem" {
		t.Errorf("title = %q", page.Title)
	}
	l := page.Data.limits()
	if l.Time != "1000 ms" || l.Memory != "32768 kB" {
		t.Errorf("limits = %+v", l)
	}
	if !page.Data.botSubmitAllowed() {
		t.Error("HDU should allow bot submit")
	}
	if p, ok := page.Data.descriptionPath(); !ok || !strings.HasPrefix(p, "/problem/description/") {
		t.Errorf("description path = %q", p)
	}

	cf, ok, _ := parseProblemPage(fixture(t, "problem_cf1a.html"))
	if !ok || cf.Data.botSubmitAllowed() {
		t.Error("CodeForces must parse and must not allow bot submit")
	}

	if _, ok, err := parseProblemPage(fixture(t, "problem_missing.html")); ok || err != nil {
		t.Errorf("missing problem: ok=%v err=%v", ok, err)
	}
}

func TestParseDescription(t *testing.T) {
	sections, samples, err := parseDescription(fixture(t, "description_hdu1000.html"), "https://cdn.example/")
	if err != nil {
		t.Fatal(err)
	}
	if len(samples) != 1 || samples[0].Input != "1 1\n" || samples[0].Output != "2\n" {
		t.Errorf("samples = %+v", samples)
	}
	titles := []string{}
	for _, s := range sections {
		titles = append(titles, s.Title)
		if strings.Contains(s.HTML, "vjudge_sample") {
			t.Error("sample table left inside a section")
		}
	}
	if strings.Join(titles, ",") != ",Input,Output" {
		t.Errorf("section titles = %q", titles)
	}
}

func TestParseSubmitResponse(t *testing.T) {
	if id, err := parseSubmitResponse([]byte(`{"runId":74501927}`)); err != nil || id != "74501927" {
		t.Fatalf("id=%q err=%v", id, err)
	}
	_, err := parseSubmitResponse([]byte(`{"error":{"i18nKey":"submit.error.submit_method_not_allowed"}}`))
	if !errors.Is(err, domain.ErrSubmitNotAllowed) {
		t.Fatalf("err = %v, want ErrSubmitNotAllowed", err)
	}
	_, err = parseSubmitResponse([]byte(`{"error":{"i18nKey":"submit.error.illegal_language"}}`))
	var rej *domain.SubmitRejectedError
	if !errors.As(err, &rej) || !strings.Contains(rej.Reason, "language") {
		t.Fatalf("err = %v", err)
	}
	_, err = parseSubmitResponse([]byte(`{"error":"Old style text"}`))
	if !errors.As(err, &rej) || rej.Reason != "Old style text" {
		t.Fatalf("err = %v", err)
	}
}

func TestParseSolution(t *testing.T) {
	v, err := parseSolution(fixture(t, "solution_ac.json"))
	if err != nil {
		t.Fatal(err)
	}
	if v.Status != domain.StatusAccepted || v.TimeMS == nil || *v.TimeMS != 0 || v.MemoryKB == nil || *v.MemoryKB != 1232 {
		t.Fatalf("verdict = %+v", v)
	}

	v, _ = parseSolution([]byte(`{"status":"Judging","statusType":2,"processing":true}`))
	if v.Status != domain.StatusRunning || v.TimeMS != nil {
		t.Fatalf("running verdict = %+v", v)
	}
	v, _ = parseSolution([]byte(`{"status":"Wrong Answer","statusCanonical":"WA","statusType":1,"processing":false,"runtime":15,"memory":900}`))
	if v.Status != domain.StatusWrongAnswer || *v.TimeMS != 15 {
		t.Fatalf("wa verdict = %+v", v)
	}
}

func TestLooksLikeProblemNumber(t *testing.T) {
	for in, want := range map[string]bool{"1000": true, "abc312_d": true, "1A": true, "leap year": false, "Graph": false, "": false} {
		if got := looksLikeProblemNumber(in); got != want {
			t.Errorf("%q: got %v want %v", in, got, want)
		}
	}
}

// fakeVJudge serves the saved pages and requires login like the real site.
func fakeVJudge(t *testing.T) *httptest.Server {
	loggedIn := false
	mux := http.NewServeMux()
	mux.HandleFunc("/util/cfg", func(w http.ResponseWriter, r *http.Request) { w.Write(fixture(t, "cfg.json")) })
	mux.HandleFunc("/user/checkLogInStatus", func(w http.ResponseWriter, r *http.Request) {
		if loggedIn {
			w.Write([]byte("true"))
		} else {
			w.Write([]byte("false"))
		}
	})
	mux.HandleFunc("POST /user/login", func(w http.ResponseWriter, r *http.Request) {
		loggedIn = r.FormValue("username") == "bot" && r.FormValue("password") == "pw"
	})
	mux.HandleFunc("/problem/HDU-1000", func(w http.ResponseWriter, r *http.Request) {
		if !loggedIn {
			http.Redirect(w, r, "/?login=1", http.StatusFound)
			return
		}
		w.Write(fixture(t, "problem_hdu1000.html"))
	})
	mux.HandleFunc("/problem/description/", func(w http.ResponseWriter, r *http.Request) { w.Write(fixture(t, "description_hdu1000.html")) })
	mux.HandleFunc("POST /problem/submit/HDU-1000", func(w http.ResponseWriter, r *http.Request) {
		if r.FormValue("method") != "0" || r.FormValue("language") != "0" {
			w.Write([]byte(`{"error":"bad form"}`))
			return
		}
		w.Write([]byte(`{"runId":42}`))
	})
	mux.HandleFunc("/solution/data/42", func(w http.ResponseWriter, r *http.Request) { w.Write(fixture(t, "solution_ac.json")) })
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("home")) })
	return httptest.NewServer(mux)
}

func TestAdapterAgainstFakeSite(t *testing.T) {
	srv := fakeVJudge(t)
	defer srv.Close()
	a := New(webclient.New(webclient.Options{Name: "VJudge"}), judge.Credentials{Username: "bot", Password: "pw"}, srv.URL)
	ctx := context.Background()

	p, err := a.Problem(ctx, domain.ProblemRef{OJ: "HDU", ID: "1000"})
	if err != nil {
		t.Fatal(err)
	}
	if p.Title != "A + B Problem" || len(p.Samples) != 1 || !p.SubmitAllowed {
		t.Fatalf("problem = %+v", p)
	}

	langs, err := a.Languages(ctx, domain.ProblemRef{OJ: "HDU", ID: "1000"})
	if err != nil || len(langs) == 0 {
		t.Fatalf("langs=%v err=%v", langs, err)
	}

	runID, err := a.Submit(ctx, domain.SubmitRequest{Problem: domain.ProblemRef{OJ: "HDU", ID: "1000"}, LanguageID: "0", Source: "int main(){}"})
	if err != nil || runID != "42" {
		t.Fatalf("runID=%q err=%v", runID, err)
	}
	v, err := a.Verdict(ctx, runID)
	if err != nil || v.Status != domain.StatusAccepted {
		t.Fatalf("verdict=%+v err=%v", v, err)
	}
}

func TestAdapterWrongPasswordIsAuthError(t *testing.T) {
	srv := fakeVJudge(t)
	defer srv.Close()
	a := New(webclient.New(webclient.Options{Name: "VJudge"}), judge.Credentials{Username: "bot", Password: "nope"}, srv.URL)
	_, err := a.Problem(context.Background(), domain.ProblemRef{OJ: "HDU", ID: "1000"})
	if !errors.Is(err, domain.ErrJudgeAuth) {
		t.Fatalf("err = %v, want ErrJudgeAuth", err)
	}
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
