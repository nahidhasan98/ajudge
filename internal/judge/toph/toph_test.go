package toph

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

func TestParseSearch(t *testing.T) {
	items, err := parseSearch(fixture(t, "search.html"))
	if err != nil {
		t.Fatal(err)
	}
	if len(items) == 0 || items[0].Ref != (domain.ProblemRef{OJ: "Toph", ID: "add-them-up"}) || items[0].Title != "Add Them Up" {
		t.Fatalf("items = %+v", items)
	}
}

func TestParseProblem(t *testing.T) {
	page, ok, err := parseProblem(fixture(t, "problem_add_them_up.html"), "add-them-up")
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	p := page.Problem
	if p.Title != "Add Them Up" || p.Limits.Time != "1s" || p.Limits.Memory != "512 MB" {
		t.Errorf("problem header = %q %+v", p.Title, p.Limits)
	}
	if len(p.Samples) != 1 || p.Samples[0].Input != "4 5\n" || p.Samples[0].Output != "9\n" {
		t.Errorf("samples = %+v", p.Samples)
	}
	var titles []string
	for _, s := range p.Sections {
		titles = append(titles, s.Title)
		if strings.Contains(s.HTML, "katex-html") {
			t.Error("pre-rendered KaTeX left in statement")
		}
	}
	if strings.Join(titles, ",") != ",Input,Output" {
		t.Errorf("section titles = %q", titles)
	}
	if !strings.Contains(p.Sections[1].HTML, "$A$") {
		t.Errorf("math not converted to TeX: %s", p.Sections[1].HTML)
	}
	if page.ProblemID != "5be6914543ca9d0001941352" {
		t.Errorf("problem id = %q", page.ProblemID)
	}

	if _, ok, _ := parseProblem([]byte("<html><body>Not found</body></html>"), "x"); ok {
		t.Error("empty page parsed as a problem")
	}
}

func TestParseVerdict(t *testing.T) {
	page := func(label, cpu, mem string) []byte {
		return []byte(`<div class="submview__title"><span class="label">` + label + `</span></div>
<div class="submview__stats"><div class="submview__stat"><span class="text">` + cpu + `</span></div>
<div class="submview__stat"><span class="text">` + mem + `</span></div></div>`)
	}
	v, err := parseVerdict(page("Accepted", "0.001s CPU", "1.5 MB"))
	if err != nil || v.Status != domain.StatusAccepted || *v.TimeMS != 1 || *v.MemoryKB != 1536 {
		t.Fatalf("v=%+v err=%v", v, err)
	}
	v, _ = parseVerdict(page("Running (2/6)", "", ""))
	if v.Status != domain.StatusRunning || v.Progress == nil || v.Progress.Total != 6 || v.TimeMS != nil {
		t.Fatalf("running v=%+v", v)
	}
	if _, err := parseVerdict([]byte("<html></html>")); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
}

func TestParseSubmitResponse(t *testing.T) {
	if id, err := parseSubmitResponse(201, []byte(`{"id":"abc","prettyId":1234}`)); err != nil || id != "1234" {
		t.Fatalf("id=%q err=%v", id, err)
	}
	if _, err := parseSubmitResponse(400, []byte(`{"message":"Source too large"}`)); !errors.Is(err, domain.ErrSubmitRejected) {
		t.Fatalf("err = %v", err)
	}
}

func TestAdapterAgainstFakeSite(t *testing.T) {
	const token = "tok123"
	loggedIn := false
	mux := http.NewServeMux()
	home := func(w http.ResponseWriter) {
		if loggedIn {
			w.Write([]byte(`<script>toph=new Toph({tokenId:"` + token + `"})</script><a href="/u/bot">bot</a>`))
		} else {
			w.Write([]byte(`<script>toph=new Toph({tokenId:null})</script>`))
		}
	}
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) { home(w) })
	mux.HandleFunc("POST /login", func(w http.ResponseWriter, r *http.Request) {
		loggedIn = r.FormValue("handle") == "bot" && r.FormValue("password") == "pw"
		home(w)
	})
	mux.HandleFunc("/p/add-them-up", func(w http.ResponseWriter, r *http.Request) { w.Write(fixture(t, "problem_add_them_up.html")) })
	mux.HandleFunc("/api/problems/5be6914543ca9d0001941352/languages", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Token "+token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Write([]byte(`[{"id":"cpp17","label":"C++17 GCC","exts":[".cpp"],"enabled":true},{"id":"old","label":"Old","enabled":true,"discontinued":true}]`))
	})
	mux.HandleFunc("POST /api/problems/5be6914543ca9d0001941352/submissions", func(w http.ResponseWriter, r *http.Request) {
		_, fh, err := r.FormFile("source")
		if err != nil || r.FormValue("languageId") != "cpp17" || fh.Filename != "solution.cpp" {
			http.Error(w, `{"message":"bad form"}`, http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusCreated)
		w.Write([]byte(`{"prettyId":99}`))
	})
	mux.HandleFunc("/s/99", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`<div class="submview__title"><span class="label">Accepted</span></div>`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	a := New(webclient.New(webclient.Options{Name: "Toph"}), judge.Credentials{Username: "bot", Password: "pw"}, srv.URL)
	ctx := context.Background()
	ref := domain.ProblemRef{OJ: "Toph", ID: "add-them-up"}

	langs, err := a.Languages(ctx, ref)
	if err != nil || len(langs) != 1 || langs[0].ID != "cpp17" {
		t.Fatalf("langs=%+v err=%v", langs, err)
	}
	runID, err := a.Submit(ctx, domain.SubmitRequest{Problem: ref, LanguageID: "cpp17", Source: "int main(){}"})
	if err != nil || runID != "99" {
		t.Fatalf("runID=%q err=%v", runID, err)
	}
	v, err := a.Verdict(ctx, runID)
	if err != nil || v.Status != domain.StatusAccepted {
		t.Fatalf("v=%+v err=%v", v, err)
	}
	if _, err := a.Submit(ctx, domain.SubmitRequest{Problem: ref, LanguageID: "old", Source: "x"}); !errors.Is(err, domain.ErrSubmitRejected) {
		t.Fatalf("discontinued language: err = %v", err)
	}
}
