package store

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestResolveRootPrecedence(t *testing.T) {
	t.Setenv(EnvDir, "/tmp/from-env")
	t.Setenv("XDG_DATA_HOME", "/tmp/from-xdg")

	got, err := ResolveRoot("/tmp/from-flag")
	if err != nil {
		t.Fatal(err)
	}
	if got != "/tmp/from-flag" {
		t.Fatalf("expected flag dir, got %s", got)
	}

	got, err = ResolveRoot("")
	if err != nil {
		t.Fatal(err)
	}
	if got != "/tmp/from-env" {
		t.Fatalf("expected env dir, got %s", got)
	}

	t.Setenv(EnvDir, "")
	got, err = ResolveRoot("")
	if err != nil {
		t.Fatal(err)
	}
	if got != filepath.Join("/tmp/from-xdg", "ghsp") {
		t.Fatalf("expected xdg dir, got %s", got)
	}
}

func TestSaveLoadListAndDelete(t *testing.T) {
	root := t.TempDir()
	now := time.Now().UTC().Truncate(time.Second)

	item := &ArchivedItem{
		Kind:       KindIssue,
		Owner:      "octocat",
		Repo:       "example-repo",
		Number:     456,
		Title:      "Test issue",
		State:      "OPEN",
		Author:     "alice",
		Labels:     []Label{{Name: "bug"}, {Name: "security"}},
		CreatedAt:  now,
		UpdatedAt:  now,
		ArchivedAt: now,
	}

	if err := SaveItem(root, item); err != nil {
		t.Fatal(err)
	}

	expectedPRDir := filepath.Join(root, "octocat", "example-repo", "pull", "2000")
	if got := ItemDir(root, "octocat", "example-repo", KindPR, 2000); got != expectedPRDir {
		t.Fatalf("expected PR dir %s, got %s", expectedPRDir, got)
	}
	expectedIssueDir := filepath.Join(root, "octocat", "example-repo", "issue", "2000")
	if got := ItemDir(root, "octocat", "example-repo", KindIssue, 2000); got != expectedIssueDir {
		t.Fatalf("expected issue dir %s, got %s", expectedIssueDir, got)
	}

	loaded, err := LoadItem(root, "octocat", "example-repo", KindIssue, 456)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Title != item.Title || len(loaded.Labels) != 2 {
		t.Fatalf("unexpected loaded item: %+v", loaded)
	}

	list, err := ListItems(root, "octocat", "example-repo", KindIssue, "alice")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Number != 456 {
		t.Fatalf("unexpected list result: %+v", list)
	}

	if err := SaveFile(root, "../escape.txt", []byte("bad")); err == nil {
		t.Fatal("expected SaveFile to reject path traversal")
	}
	if err := SaveFile(root, "/tmp/abs.txt", []byte("bad")); err == nil {
		t.Fatal("expected SaveFile to reject absolute path")
	}

	if err := DeleteItem(root, "octocat", "example-repo", KindIssue, 456); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadItem(root, "octocat", "example-repo", KindIssue, 456); !os.IsNotExist(err) {
		t.Fatalf("expected deleted item to be gone, got err=%v", err)
	}

	if err := SaveItem(root, item); err != nil {
		t.Fatal(err)
	}
	if err := DeleteRepo(root, "octocat", "example-repo"); err != nil {
		t.Fatal(err)
	}
	listAfterRepoDel, err := ListItems(root, "octocat", "example-repo", KindIssue, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(listAfterRepoDel) != 0 {
		t.Fatalf("expected 0 items after DeleteRepo, got %d", len(listAfterRepoDel))
	}

	if err := SaveItem(root, item); err != nil {
		t.Fatal(err)
	}
	if err := DeleteAll(root); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatalf("expected root to be deleted, got err=%v", err)
	}
}
