package gh

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/cli/go-gh/v2/pkg/repository"
	"github.com/devxdh/ghsp/internal/store"
)

var validSlugRe = regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)

// Target identifies a specific PR or Issue to archive.
type Target struct {
	Owner  string
	Repo   string
	Kind   store.ItemKind
	Number int
}

// SearchResult represents a PR or Issue found via GitHub search.
type SearchResult struct {
	Kind      store.ItemKind `json:"kind"`
	Owner     string         `json:"owner"`
	Repo      string         `json:"repo"`
	Number    int            `json:"number"`
	Title     string         `json:"title"`
	Author    string         `json:"author"`
	State     string         `json:"state"`
	Labels    []string       `json:"labels,omitempty"`
	CreatedAt string         `json:"created_at"`
	URL       string         `json:"url"`
}

// ParseRepo splits "owner/repo" or falls back to the current git repository.
func ParseRepo(repoFlag string) (string, string, error) {
	if strings.TrimSpace(repoFlag) != "" {
		parts := strings.Split(strings.TrimSpace(repoFlag), "/")
		if len(parts) != 2 || !validSlugRe.MatchString(parts[0]) || !validSlugRe.MatchString(parts[1]) || parts[0] == ".." || parts[1] == ".." {
			return "", "", fmt.Errorf("invalid repo %q: expected owner/repo", repoFlag)
		}
		return parts[0], parts[1], nil
	}
	repo, err := repository.Current()
	if err != nil {
		return "", "", fmt.Errorf("could not determine repository (use -R owner/repo): %w", err)
	}
	return repo.Owner, repo.Name, nil
}

// ParseTargetURL parses a GitHub PR or Issue URL such as:
// https://github.com/owner/repo/pull/123
// https://github.com/owner/repo/issues/456
func ParseTargetURL(raw string) (Target, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return Target{}, fmt.Errorf("invalid GitHub URL %q", raw)
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 4 {
		return Target{}, fmt.Errorf("unrecognized GitHub PR/Issue URL %q", raw)
	}
	if !validSlugRe.MatchString(parts[0]) || !validSlugRe.MatchString(parts[1]) || parts[0] == ".." || parts[1] == ".." {
		return Target{}, fmt.Errorf("invalid owner/repo in URL %q", raw)
	}
	num, err := strconv.Atoi(parts[3])
	if err != nil || num <= 0 {
		return Target{}, fmt.Errorf("invalid PR/Issue number in URL %q", raw)
	}
	var kind store.ItemKind
	switch parts[2] {
	case "pull", "pulls":
		kind = store.KindPR
	case "issues", "issue":
		kind = store.KindIssue
	default:
		return Target{}, fmt.Errorf("URL %q is neither a pull request nor an issue", raw)
	}
	return Target{
		Owner:  parts[0],
		Repo:   parts[1],
		Kind:   kind,
		Number: num,
	}, nil
}
