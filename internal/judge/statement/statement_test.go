package statement

import (
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

func TestSanitizeRemovesScriptsAndHandlers(t *testing.T) {
	in := `<p onclick="x()">Hi<script>alert(1)</script> <a href="javascript:evil()">x</a><img src="https://cdn/x.png" onerror="y()"></p>`
	out := Sanitize(in)
	for _, bad := range []string{"<script", "onclick", "onerror", "javascript:"} {
		if strings.Contains(out, bad) {
			t.Errorf("sanitized output still contains %q: %s", bad, out)
		}
	}
	if !strings.Contains(out, `src="https://cdn/x.png"`) {
		t.Errorf("image was dropped: %s", out)
	}
}

func TestKatexToTeX(t *testing.T) {
	doc, _ := goquery.NewDocumentFromReader(strings.NewReader(
		`<p>Sum <span class="katex"><span class="katex-mathml"><math><annotation encoding="application/x-tex">A+B</annotation></math></span><span class="katex-html">A+B</span></span>.</p>`))
	KatexToTeX(doc.Selection)
	got, _ := doc.Find("p").Html()
	if got != `Sum <span class="math-inline">$A+B$</span>.` {
		t.Fatalf("got %q", got)
	}
}
