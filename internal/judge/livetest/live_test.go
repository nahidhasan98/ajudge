//go:build live

// Package livetest submits real solutions through the real judges. It is
// excluded from normal test runs. Run with:
//
//	VJUDGE_USERNAME=... VJUDGE_PASSWORD=... TOPH_USERNAME=... TOPH_PASSWORD=... \
//	  go test -tags live -v ./internal/judge/livetest/
package livetest

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/nahidhasan98/ajudge/internal/domain"
	"github.com/nahidhasan98/ajudge/internal/judge"
	"github.com/nahidhasan98/ajudge/internal/judge/toph"
	"github.com/nahidhasan98/ajudge/internal/judge/vjudge"
	"github.com/nahidhasan98/ajudge/internal/judge/webclient"
)

const aPlusB = `#include <stdio.h>
int main(){long long a,b;while(scanf("%lld %lld",&a,&b)==2)printf("%lld\n",a+b);return 0;}
`

func creds(t *testing.T, prefix string) judge.Credentials {
	c := judge.Credentials{Username: os.Getenv(prefix + "_USERNAME"), Password: os.Getenv(prefix + "_PASSWORD")}
	if !c.Configured() {
		t.Skipf("%s_USERNAME / %s_PASSWORD not set", prefix, prefix)
	}
	return c
}

// submitAndWait submits and polls until the verdict is final.
func submitAndWait(t *testing.T, j judge.Judge, req domain.SubmitRequest) domain.Verdict {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	runID, err := j.Submit(ctx, req)
	if err != nil {
		t.Fatalf("submit: %v", err)
	}
	t.Logf("%s run id %s", j.Name(), runID)
	for {
		v, err := j.Verdict(ctx, runID)
		if err != nil {
			t.Fatalf("verdict: %v", err)
		}
		t.Logf("  %s (%s) progress=%v", v.Status, v.Text, v.Progress)
		if v.Status.Final() {
			return v
		}
		select {
		case <-ctx.Done():
			t.Fatal("verdict did not become final in time")
		case <-time.After(3 * time.Second):
		}
	}
}

func TestVJudgeSubmitHDU1000(t *testing.T) {
	a := vjudge.New(webclient.New(webclient.Options{Name: "VJudge"}), creds(t, "VJUDGE"), "")
	v := submitAndWait(t, a, domain.SubmitRequest{
		Problem: domain.ProblemRef{OJ: "HDU", ID: "1000"}, LanguageID: "0", Source: aPlusB,
	})
	if v.Status != domain.StatusAccepted {
		t.Fatalf("verdict = %+v, want AC", v)
	}
}

func TestVJudgeBotSubmitBlockedOnCodeForces(t *testing.T) {
	a := vjudge.New(webclient.New(webclient.Options{Name: "VJudge"}), creds(t, "VJUDGE"), "")
	_, err := a.Submit(context.Background(), domain.SubmitRequest{
		Problem: domain.ProblemRef{OJ: "CodeForces", ID: "1A"}, LanguageID: "54", Source: aPlusB,
	})
	if err == nil {
		t.Fatal("expected CodeForces bot submit to be refused")
	}
	t.Logf("refused as expected: %v", err)
}

func TestTophSubmitAddThemUp(t *testing.T) {
	a := toph.New(webclient.New(webclient.Options{Name: "Toph"}), creds(t, "TOPH"), "")
	ref := domain.ProblemRef{OJ: "Toph", ID: "add-them-up"}
	langs, err := a.Languages(context.Background(), ref)
	if err != nil {
		t.Fatal(err)
	}
	langID := ""
	for _, l := range langs {
		if l.Name == "C11 GCC 13.2" || (langID == "" && len(l.Name) > 3 && l.Name[:3] == "C++") {
			langID = l.ID
		}
	}
	if langID == "" {
		t.Fatalf("no C/C++ language in %v", langs)
	}
	v := submitAndWait(t, a, domain.SubmitRequest{Problem: ref, LanguageID: langID, Source: aPlusB})
	if v.Status != domain.StatusAccepted {
		t.Fatalf("verdict = %+v, want AC", v)
	}
}
