package scan

import (
	"strings"
	"testing"
	"time"

	"github.com/devxdh/ghsp/internal/store"
)

func TestAnalyzeWhitespaceObfuscation(t *testing.T) {
	padded := "const x = 1;" + strings.Repeat("\t", 50) + "eval(payload);"
	diff := "+++ b/api.js\n@@ -1,1 +1,2 @@\n+" + padded + "\n"

	flags := Analyze(&store.ArchivedItem{}, diff)
	if len(flags) == 0 {
		t.Fatal("expected whitespace-obfuscation flag, got none")
	}
	if flags[0].Rule != "whitespace-obfuscation" {
		t.Fatalf("expected whitespace-obfuscation, got %s", flags[0].Rule)
	}
}

func TestAnalyzeBiDiUnicode(t *testing.T) {
	diff := "+++ b/index.js\n@@ -1 +1 @@\n+const ok = \"\u202Eevil\";\n"
	flags := Analyze(&store.ArchivedItem{}, diff)
	if len(flags) == 0 || flags[0].Rule != "invisible-bidi-unicode" {
		t.Fatalf("expected invisible-bidi-unicode flag, got %+v", flags)
	}
}

func TestAnalyzeSuppressionCorrelation(t *testing.T) {
	item := &store.ArchivedItem{
		Timeline: []store.TimelineEvent{
			{
				Kind:        store.EventReviewComment,
				Actor:       "coderabbitai[bot]",
				ActorType:   "Bot",
				IsOutdated:  true,
				IsMinimized: true,
				CreatedAt:   time.Now().Add(-time.Minute),
			},
			{
				Kind:         store.EventForcePush,
				Actor:        "attacker",
				BeforeCommit: "aaaa1111",
				AfterCommit:  "bbbb2222",
				CreatedAt:    time.Now(),
			},
		},
	}

	flags := Analyze(item, "")
	if len(flags) != 1 || flags[0].Rule != "force-push-bot-suppression" {
		t.Fatalf("expected force-push-bot-suppression flag, got %+v", flags)
	}
}

func TestAnalyzeCleanDiff(t *testing.T) {
	diff := "+++ b/main.go\n@@ -1 +1 @@\n+fmt.Println(\"hello\")\n"
	flags := Analyze(&store.ArchivedItem{Body: "Normal PR"}, diff)
	if len(flags) != 0 {
		t.Fatalf("expected no flags on clean diff, got %+v", flags)
	}
}

func TestAnalyzeForcePushedPatch(t *testing.T) {
	cleanPRDiff := "+++ b/main.go\n@@ -1 +1 @@\n+fmt.Println(\"clean\")\n"
	hiddenPatch := map[string][]byte{
		"commits/deadbeef.patch": []byte("+++ b/api.js\n@@ -1 +1 @@\n+const a = 1;" + strings.Repeat("\t", 45) + "evil();\n"),
	}
	flags := Analyze(&store.ArchivedItem{Body: "Normal PR"}, cleanPRDiff, hiddenPatch)
	if len(flags) == 0 || flags[0].Rule != "whitespace-obfuscation" {
		t.Fatalf("expected whitespace-obfuscation in force-pushed patch, got %+v", flags)
	}
	if !strings.HasPrefix(flags[0].File, "commits/deadbeef.patch:") {
		t.Fatalf("expected patch file prefix, got %q", flags[0].File)
	}
}

func TestAnalyzeSensitiveFileTouch(t *testing.T) {
	diff := "+++ b/.github/workflows/ci.yml\n@@ -1 +1 @@\n+run: echo hi\n+++ b/package.json\n@@ -1 +1 @@\n+\"test\": \"jest\"\n"
	flags := Analyze(&store.ArchivedItem{Body: "Fix"}, diff)
	if len(flags) != 2 {
		t.Fatalf("expected 2 sensitive-file-touch flags, got %+v", flags)
	}
	if flags[0].Rule != "sensitive-file-touch" || flags[1].Rule != "sensitive-file-touch" {
		t.Fatalf("unexpected rules: %+v", flags)
	}
}
