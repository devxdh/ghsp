package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/devxdh/ghsp/internal/gh"
	"github.com/devxdh/ghsp/internal/render"
	"github.com/devxdh/ghsp/internal/store"
)

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func TestCompletionGeneration(t *testing.T) {
	cmd := NewRootCmd()
	var buf bytes.Buffer
	if err := cmd.GenBashCompletionV2(&buf, true); err != nil || buf.Len() == 0 {
		t.Fatalf("bash completion failed: err=%v len=%d", err, buf.Len())
	}
	buf.Reset()
	if err := cmd.GenZshCompletion(&buf); err != nil || buf.Len() == 0 {
		t.Fatalf("zsh completion failed: err=%v len=%d", err, buf.Len())
	}
	buf.Reset()
	if err := cmd.GenFishCompletion(&buf, true); err != nil || buf.Len() == 0 {
		t.Fatalf("fish completion failed: err=%v len=%d", err, buf.Len())
	}
	buf.Reset()
	if err := cmd.GenPowerShellCompletionWithDesc(&buf); err != nil || buf.Len() == 0 {
		t.Fatalf("powershell completion failed: err=%v len=%d", err, buf.Len())
	}
}

func TestRealArchiveAndOfflineReplay(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping live GitHub test in -short mode")
	}

	client, err := gh.NewClient()
	if err != nil {
		t.Fatalf("gh client init failed (ensure `gh auth login` is active): %v", err)
	}
	if client.Token() == "" {
		t.Fatal("expected non-empty gh token from active `gh` session")
	}

	root := t.TempDir()

	// 1. Archive real PR (override with GHSP_TEST_PR_URL if desired).
	prURL := envOrDefault("GHSP_TEST_PR_URL", "https://github.com/cli/cli/pull/15183")
	prTarget, err := gh.ParseTargetURL(prURL)
	if err != nil {
		t.Fatal(err)
	}
	if err := ArchiveTarget(client, root, prTarget); err != nil {
		t.Fatalf("archive PR %s: %v", prURL, err)
	}

	prItem, err := store.LoadItem(root, prTarget.Owner, prTarget.Repo, store.KindPR, prTarget.Number)
	if err != nil {
		t.Fatalf("load archived PR #%d: %v", prTarget.Number, err)
	}
	if prItem.Number != prTarget.Number || prItem.Title == "" || prItem.Author == "" {
		t.Fatalf("archived PR missing core fields: %+v", prItem)
	}

	prDir := store.ItemDir(root, prTarget.Owner, prTarget.Repo, store.KindPR, prTarget.Number)
	if _, err := os.Stat(filepath.Join(prDir, "pr.diff")); err != nil {
		t.Fatalf("expected pr.diff to be saved: %v", err)
	}
	if _, err := os.Stat(filepath.Join(prDir, "pr.patch")); err != nil {
		t.Fatalf("expected pr.patch to be saved: %v", err)
	}
	if _, err := os.Stat(filepath.Join(prDir, "report.md")); err != nil {
		t.Fatalf("expected report.md to be saved: %v", err)
	}

	for i := 1; i < len(prItem.Timeline); i++ {
		if prItem.Timeline[i].CreatedAt.Before(prItem.Timeline[i-1].CreatedAt) {
			t.Fatalf("PR timeline out of chronological order at index %d", i)
		}
	}

	// 2. Archive real Issue (override with GHSP_TEST_ISSUE_URL if desired).
	issueURL := envOrDefault("GHSP_TEST_ISSUE_URL", "https://github.com/cli/cli/issues/15188")
	issueTarget, err := gh.ParseTargetURL(issueURL)
	if err != nil {
		t.Fatal(err)
	}
	if err := ArchiveTarget(client, root, issueTarget); err != nil {
		t.Fatalf("archive Issue %s: %v", issueURL, err)
	}

	issueItem, err := store.LoadItem(root, issueTarget.Owner, issueTarget.Repo, store.KindIssue, issueTarget.Number)
	if err != nil {
		t.Fatalf("load archived Issue #%d: %v", issueTarget.Number, err)
	}
	if issueItem.Number != issueTarget.Number || issueItem.Title == "" || issueItem.Author == "" {
		t.Fatalf("archived Issue missing core fields: %+v", issueItem)
	}

	// 3. Offline replay rendering checks (no network).
	var prBuf bytes.Buffer
	if err := render.PrintItemView(&prBuf, prItem, true); err != nil {
		t.Fatalf("render PR view: %v", err)
	}
	if !strings.Contains(prBuf.String(), prItem.Title) {
		t.Fatalf("PR view output missing title")
	}

	var issueBuf bytes.Buffer
	if err := render.PrintItemView(&issueBuf, issueItem, true); err != nil {
		t.Fatalf("render Issue view: %v", err)
	}
	if !strings.Contains(issueBuf.String(), issueItem.Title) {
		t.Fatalf("Issue view output missing title")
	}

	// 4. Author search against real GitHub API using PR's author.
	results, err := client.SearchByAuthor(prTarget.Owner, prTarget.Repo, "", prItem.Author)
	if err != nil {
		t.Fatalf("SearchByAuthor(%s): %v", prItem.Author, err)
	}
	foundPR := false
	for _, r := range results {
		if r.Kind == store.KindPR && r.Number == prTarget.Number {
			foundPR = true
			break
		}
	}
	if !foundPR {
		t.Fatalf("expected SearchByAuthor for %s to include PR #%d (got %d results)", prItem.Author, prTarget.Number, len(results))
	}
}

func TestEndToEndBinaryCLI(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping live binary E2E test in -short mode")
	}

	binPath := filepath.Join(t.TempDir(), "ghsp")
	build := exec.Command("go", "build", "-o", binPath, "../..")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build ghsp binary: %v\n%s", err, string(out))
	}

	archiveDir := t.TempDir()
	prURL := envOrDefault("GHSP_TEST_PR_URL", "https://github.com/cli/cli/pull/15183")
	issueURL := envOrDefault("GHSP_TEST_ISSUE_URL", "https://github.com/cli/cli/issues/15188")

	prTarget, err := gh.ParseTargetURL(prURL)
	if err != nil {
		t.Fatal(err)
	}
	issueTarget, err := gh.ParseTargetURL(issueURL)
	if err != nil {
		t.Fatal(err)
	}
	repoSlug := prTarget.Owner + "/" + prTarget.Repo

	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command(binPath, args...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("ghsp %s failed: %v\n%s", strings.Join(args, " "), err, string(out))
		}
		return string(out)
	}

	// 1. Archive via URLs
	out := run("archive", "--dir", archiveDir, prURL, issueURL)
	if !strings.Contains(out, "Archived PR") || !strings.Contains(out, "Archived Issue") {
		t.Fatalf("unexpected archive output: %s", out)
	}

	// 2. List PRs & Issues (--json and table)
	prListJSON := run("pr", "list", "--dir", archiveDir, "-R", repoSlug, "--json")
	var prs []store.ArchivedItem
	if err := json.Unmarshal([]byte(prListJSON), &prs); err != nil || len(prs) != 1 {
		t.Fatalf("expected 1 PR in JSON list, got err=%v len=%d", err, len(prs))
	}

	issueListOut := run("issue", "list", "--dir", archiveDir, "--all")
	if !strings.Contains(issueListOut, strconv.Itoa(issueTarget.Number)) {
		t.Fatalf("expected issue #%d in list output, got:\n%s", issueTarget.Number, issueListOut)
	}

	// 3. View PR & Issue offline with --comments (with -R, without -R fallback, and via URL)
	prViewOut := run("pr", "view", strconv.Itoa(prTarget.Number), "--dir", archiveDir, "-R", repoSlug, "--comments")
	if !strings.Contains(prViewOut, prs[0].Title) {
		t.Fatalf("pr view missing title")
	}
	prViewFallback := run("pr", "view", strconv.Itoa(prTarget.Number), "--dir", archiveDir)
	if !strings.Contains(prViewFallback, prs[0].Title) {
		t.Fatalf("pr view without -R fallback missing title")
	}
	prViewURL := run("pr", "view", prURL, "--dir", archiveDir)
	if !strings.Contains(prViewURL, prs[0].Title) {
		t.Fatalf("pr view by URL missing title")
	}
	prViewMD := run("pr", "view", strconv.Itoa(prTarget.Number), "--dir", archiveDir, "--md")
	if !strings.Contains(prViewMD, "# "+prs[0].Title) {
		t.Fatalf("pr view --md missing markdown title")
	}

	// 3b. Status overview command
	statusOut := run("status", "--dir", archiveDir)
	if !strings.Contains(statusOut, "1 PR(s), 1 Issue(s)") {
		t.Fatalf("unexpected status output:\n%s", statusOut)
	}

	issueViewOut := run("issue", "view", strconv.Itoa(issueTarget.Number), "--dir", archiveDir, "-R", repoSlug, "--comments")
	if !strings.Contains(issueViewOut, strconv.Itoa(issueTarget.Number)) {
		t.Fatalf("issue view missing number")
	}

	// 4. PR diff offline
	diffOut := run("pr", "diff", strconv.Itoa(prTarget.Number), "--dir", archiveDir, "-R", repoSlug)
	if !strings.Contains(diffOut, "diff --git") {
		t.Fatalf("expected unified diff output, got:\n%s", diffOut)
	}

	// 5. Author --list-only against live GitHub
	authorOut := run("archive", "-R", repoSlug, "--author", prs[0].Author, "--list-only")
	if !strings.Contains(authorOut, strconv.Itoa(prTarget.Number)) {
		t.Fatalf("expected author list-only output to include #%d, got:\n%s", prTarget.Number, authorOut)
	}

	// 6. Autocomplete (__complete) returns archived PR number
	compOut := run("__complete", "--dir", archiveDir, "-R", repoSlug, "pr", "view", "")
	if !strings.Contains(compOut, strconv.Itoa(prTarget.Number)) {
		t.Fatalf("expected __complete to suggest %d, got:\n%s", prTarget.Number, compOut)
	}

	// 7. Delete single PR by URL and then --all
	delOut := run("delete", "--dir", archiveDir, prURL)
	if !strings.Contains(delOut, "Deleted archived pr") {
		t.Fatalf("unexpected delete output: %s", delOut)
	}
	delAllOut := run("delete", "--dir", archiveDir, "--all")
	if !strings.Contains(delAllOut, "Deleted all local archives") {
		t.Fatalf("unexpected delete --all output: %s", delAllOut)
	}
}
