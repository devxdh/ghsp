package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/devxdh/ghsp/internal/render"
	"github.com/devxdh/ghsp/internal/store"
	"github.com/spf13/cobra"
)

func newPRCmd(rootOpts *rootOpts) *cobra.Command {
	prCmd := &cobra.Command{
		Use:   "pr",
		Short: "List, view, and diff archived pull requests offline",
	}
	prCmd.AddCommand(
		newPRListCmd(rootOpts),
		newPRViewCmd(rootOpts),
		newPRDiffCmd(rootOpts),
	)
	return prCmd
}

func newPRListCmd(rootOpts *rootOpts) *cobra.Command {
	var author string
	var asJSON bool
	var allRepos bool

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List locally archived pull requests",
		RunE: func(cmd *cobra.Command, args []string) error {
			rootDir, err := store.ResolveRoot(rootOpts.dir)
			if err != nil {
				return err
			}
			owner, repo, err := resolveOptionalRepo(rootOpts.repo, allRepos)
			if err != nil {
				return err
			}
			items, err := store.ListItems(rootDir, owner, repo, store.KindPR, author)
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSON(items)
			}
			if len(items) == 0 {
				fmt.Fprintln(os.Stdout, "No archived pull requests found.")
				return nil
			}
			render.PrintItemList(os.Stdout, items)
			return nil
		},
	}

	cmd.Flags().StringVar(&author, "author", "", "Filter archived PRs by author")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output JSON")
	cmd.Flags().BoolVar(&allRepos, "all", false, "List across all archived repositories")
	_ = cmd.RegisterFlagCompletionFunc("author", func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		return completeArchivedAuthors(rootOpts, store.KindPR, toComplete), cobra.ShellCompDirectiveNoFileComp
	})
	return cmd
}

func newPRViewCmd(rootOpts *rootOpts) *cobra.Command {
	var showComments bool
	var asJSON bool

	cmd := &cobra.Command{
		Use:   "view <number|url>",
		Short: "View an archived pull request offline",
		Args:  cobra.ExactArgs(1),
		ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			if len(args) > 0 {
				return nil, cobra.ShellCompDirectiveNoFileComp
			}
			return completeArchivedNumbers(rootOpts, store.KindPR, toComplete), cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			rootDir, err := store.ResolveRoot(rootOpts.dir)
			if err != nil {
				return err
			}
			owner, repo, num, err := resolveArchivedTarget(rootDir, rootOpts.repo, store.KindPR, args[0])
			if err != nil {
				return err
			}
			item, err := store.LoadItem(rootDir, owner, repo, store.KindPR, num)
			if err != nil {
				return fmt.Errorf("archived PR %s/%s#%d not found: %w", owner, repo, num, err)
			}
			if asJSON {
				return writeJSON(item)
			}
			return render.PrintItemView(os.Stdout, item, showComments)
		},
	}

	cmd.Flags().BoolVarP(&showComments, "comments", "c", false, "Show full chronological comments, reviews, and force-pushes")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output JSON")
	return cmd
}

func newPRDiffCmd(rootOpts *rootOpts) *cobra.Command {
	var forcePush bool
	var commitSHA string
	var allCommits bool

	cmd := &cobra.Command{
		Use:   "diff <number|url>",
		Short: "View the diff of an archived pull request offline",
		Args:  cobra.ExactArgs(1),
		ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			if len(args) > 0 {
				return nil, cobra.ShellCompDirectiveNoFileComp
			}
			return completeArchivedNumbers(rootOpts, store.KindPR, toComplete), cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			rootDir, err := store.ResolveRoot(rootOpts.dir)
			if err != nil {
				return err
			}
			owner, repo, num, err := resolveArchivedTarget(rootDir, rootOpts.repo, store.KindPR, args[0])
			if err != nil {
				return err
			}
			commitsDir := filepath.Join(store.ItemDir(rootDir, owner, repo, store.KindPR, num), "commits")

			if commitSHA != "" {
				if strings.ContainsAny(commitSHA, "/\\.") {
					return fmt.Errorf("invalid commit SHA %q", commitSHA)
				}
				matches, err := filepath.Glob(filepath.Join(commitsDir, commitSHA+"*.patch"))
				if err != nil {
					return err
				}
				if len(matches) == 0 {
					return fmt.Errorf("no archived commit patch matching %q", commitSHA)
				}
				for _, m := range matches {
					data, err := os.ReadFile(m)
					if err != nil {
						return err
					}
					fmt.Fprintf(os.Stdout, "=== %s ===\n", filepath.Base(m))
					render.PrintDiff(os.Stdout, string(data))
					fmt.Fprintln(os.Stdout)
				}
				return nil
			}

			if allCommits {
				matches, err := filepath.Glob(filepath.Join(commitsDir, "*.patch"))
				if err != nil {
					return err
				}
				if len(matches) == 0 {
					fmt.Fprintln(os.Stdout, "No commit patches archived for this PR.")
					return nil
				}
				for _, m := range matches {
					data, err := os.ReadFile(m)
					if err != nil {
						return err
					}
					fmt.Fprintf(os.Stdout, "=== %s ===\n", filepath.Base(m))
					render.PrintDiff(os.Stdout, string(data))
					fmt.Fprintln(os.Stdout)
				}
				return nil
			}

			if !forcePush {
				diffText, err := store.LoadDiff(rootDir, owner, repo, num, "pr.diff")
				if err != nil {
					return fmt.Errorf("load pr.diff: %w", err)
				}
				render.PrintDiff(os.Stdout, diffText)
				return nil
			}

			matches, err := filepath.Glob(filepath.Join(commitsDir, "forcepush-*.diff"))
			if err != nil {
				return err
			}
			if len(matches) == 0 {
				fmt.Fprintln(os.Stdout, "No force-push diffs archived for this PR.")
				return nil
			}
			for _, m := range matches {
				data, err := os.ReadFile(m)
				if err != nil {
					return err
				}
				fmt.Fprintf(os.Stdout, "=== %s ===\n", filepath.Base(m))
				render.PrintDiff(os.Stdout, string(data))
				fmt.Fprintln(os.Stdout)
			}
			return nil
		},
	}

	cmd.Flags().BoolVar(&forcePush, "force-push", false, "Show archived force-push before/after diffs")
	cmd.Flags().StringVar(&commitSHA, "commit", "", "Show archived patch for a specific commit SHA (full or prefix)")
	cmd.Flags().BoolVar(&allCommits, "commits", false, "Show all archived commit patches")
	return cmd
}

func writeJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
