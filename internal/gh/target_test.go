package gh

import (
	"testing"

	"github.com/devxdh/ghsp/internal/store"
)

func TestParseTargetURL(t *testing.T) {
	pr, err := ParseTargetURL("https://github.com/octocat/Hello-World/pull/42")
	if err != nil {
		t.Fatal(err)
	}
	if pr.Owner != "octocat" || pr.Repo != "Hello-World" || pr.Kind != store.KindPR || pr.Number != 42 {
		t.Fatalf("unexpected PR target: %+v", pr)
	}

	iss, err := ParseTargetURL("https://github.com/octocat/Hello-World/issues/99")
	if err != nil {
		t.Fatal(err)
	}
	if iss.Owner != "octocat" || iss.Repo != "Hello-World" || iss.Kind != store.KindIssue || iss.Number != 99 {
		t.Fatalf("unexpected issue target: %+v", iss)
	}
}
