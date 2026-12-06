// Package cli defines the ghsp Cobra commands, flags, and shell completion helpers.
package cli

import (
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/devxdh/ghsp/internal/gh"
	"github.com/devxdh/ghsp/internal/store"
	"github.com/spf13/cobra"
)

type rootOpts struct {
	repo string
	dir  string
}

// NewRootCmd constructs the root `ghsp` CLI command.
func NewRootCmd() *cobra.Command {
	opts := &rootOpts{}
	cmd := &cobra.Command{
		Use:   "ghsp",
		Short: "GitHub Security Peek — archive PRs & issues locally and replay them offline",
		Long:  "Archive GitHub PRs, issues, force-push commits, review threads, and attachments locally before account bans or deletions, and replay them offline in gh CLI style.",
	}

	cmd.PersistentFlags().StringVarP(&opts.repo, "repo", "R", "", "Select another repository using the [HOST/]OWNER/REPO format")
	cmd.PersistentFlags().StringVar(&opts.dir, "dir", "", "Archive storage directory (overrides GHSP_DIR and XDG_DATA_HOME)")

	_ = cmd.RegisterFlagCompletionFunc("repo", func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		return completeArchivedRepos(opts, toComplete), cobra.ShellCompDirectiveNoFileComp
	})

	cmd.AddCommand(
		newArchiveCmd(opts),
		newDeleteCmd(opts),
		newPRCmd(opts),
		newIssueCmd(opts),
		newStatusCmd(opts),
	)
	cmd.InitDefaultCompletionCmd()
	return cmd
}

// Execute runs the CLI and exits with status 1 on error.
func Execute() {
	if err := NewRootCmd().Execute(); err != nil {
		os.Exit(1)
	}
}

func resolveOptionalRepo(repoFlag string, allRepos bool) (string, string, error) {
	if allRepos {
		return "", "", nil
	}
	if strings.TrimSpace(repoFlag) != "" {
		return gh.ParseRepo(repoFlag)
	}
	// Auto-detect from current git repository if inside one; otherwise list across all archived repos.
	owner, repo, err := gh.ParseRepo("")
	if err != nil {
		return "", "", nil
	}
	return owner, repo, nil
}

// resolveArchivedTarget turns a PR/issue number or full GitHub URL into (owner, repo, number).
// If -R is omitted and the current git directory doesn't have that item archived, it checks
// all local archives and opens it automatically when only one repo has that number.
func resolveArchivedTarget(rootDir, repoFlag string, expectedKind store.ItemKind, arg string) (string, string, int, error) {
	if strings.HasPrefix(arg, "http://") || strings.HasPrefix(arg, "https://") {
		t, err := gh.ParseTargetURL(arg)
		if err != nil {
			return "", "", 0, err
		}
		if t.Kind != expectedKind {
			return "", "", 0, fmt.Errorf("URL %q is a %s, expected %s", arg, t.Kind, expectedKind)
		}
		return t.Owner, t.Repo, t.Number, nil
	}

	num, err := strconv.Atoi(strings.TrimPrefix(arg, "#"))
	if err != nil || num <= 0 {
		return "", "", 0, fmt.Errorf("invalid %s number or URL %q", expectedKind, arg)
	}

	if strings.TrimSpace(repoFlag) != "" {
		owner, repo, err := gh.ParseRepo(repoFlag)
		if err != nil {
			return "", "", 0, err
		}
		return owner, repo, num, nil
	}

	if owner, repo, err := gh.ParseRepo(""); err == nil {
		if _, loadErr := store.LoadItem(rootDir, owner, repo, expectedKind, num); loadErr == nil {
			return owner, repo, num, nil
		}
	}

	all, _ := store.ListItems(rootDir, "", "", expectedKind, "")
	var matches []*store.ArchivedItem
	for _, it := range all {
		if it.Number == num {
			matches = append(matches, it)
		}
	}
	switch len(matches) {
	case 0:
		return "", "", 0, fmt.Errorf("archived %s #%d not found (archive it first or pass -R owner/repo)", expectedKind, num)
	case 1:
		return matches[0].Owner, matches[0].Repo, num, nil
	default:
		var repos []string
		for _, m := range matches {
			repos = append(repos, m.Owner+"/"+m.Repo)
		}
		return "", "", 0, fmt.Errorf("multiple archived repos contain %s #%d (%s); specify -R owner/repo", expectedKind, num, strings.Join(repos, ", "))
	}
}

func completeArchivedRepos(opts *rootOpts, prefix string) []string {
	rootDir, err := store.ResolveRoot(opts.dir)
	if err != nil {
		return nil
	}
	seen := make(map[string]struct{})
	for _, kind := range []store.ItemKind{store.KindPR, store.KindIssue} {
		items, _ := store.ListItems(rootDir, "", "", kind, "")
		for _, it := range items {
			slug := it.Owner + "/" + it.Repo
			if prefix == "" || strings.HasPrefix(slug, prefix) {
				seen[slug] = struct{}{}
			}
		}
	}
	var out []string
	for slug := range seen {
		out = append(out, slug)
	}
	sort.Strings(out)
	return out
}

func completeArchivedNumbers(opts *rootOpts, kind store.ItemKind, prefix string) []string {
	rootDir, err := store.ResolveRoot(opts.dir)
	if err != nil {
		return nil
	}
	owner, repo, _ := resolveOptionalRepo(opts.repo, false)
	items, _ := store.ListItems(rootDir, owner, repo, kind, "")
	// If no -R was specified and the current git repo has no archived items,
	// fall back to suggesting archived items across all repos.
	if len(items) == 0 && strings.TrimSpace(opts.repo) == "" && (owner != "" || repo != "") {
		items, _ = store.ListItems(rootDir, "", "", kind, "")
	}
	var out []string
	for _, it := range items {
		numStr := strconv.Itoa(it.Number)
		if prefix == "" || strings.HasPrefix(numStr, prefix) {
			out = append(out, fmt.Sprintf("%s\t%s (%s)", numStr, it.Title, it.State))
		}
	}
	return out
}

func completeArchivedAuthors(opts *rootOpts, kind store.ItemKind, prefix string) []string {
	rootDir, err := store.ResolveRoot(opts.dir)
	if err != nil {
		return nil
	}
	owner, repo, _ := resolveOptionalRepo(opts.repo, false)
	items, _ := store.ListItems(rootDir, owner, repo, kind, "")
	seen := make(map[string]struct{})
	for _, it := range items {
		if prefix == "" || strings.HasPrefix(strings.ToLower(it.Author), strings.ToLower(prefix)) {
			seen[it.Author] = struct{}{}
		}
	}
	var out []string
	for a := range seen {
		out = append(out, a)
	}
	sort.Strings(out)
	return out
}
