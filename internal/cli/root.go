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
