package cli

import (
	"fmt"
	"os"

	"github.com/devxdh/ghsp/internal/render"
	"github.com/devxdh/ghsp/internal/store"
	"github.com/spf13/cobra"
)

func newIssueCmd(rootOpts *rootOpts) *cobra.Command {
	issueCmd := &cobra.Command{
		Use:   "issue",
		Short: "List and view archived issues offline",
	}
	issueCmd.AddCommand(
		newIssueListCmd(rootOpts),
		newIssueViewCmd(rootOpts),
	)
	return issueCmd
}

func newIssueListCmd(rootOpts *rootOpts) *cobra.Command {
	var author string
	var asJSON bool
	var allRepos bool

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List locally archived issues",
		RunE: func(cmd *cobra.Command, args []string) error {
			rootDir, err := store.ResolveRoot(rootOpts.dir)
			if err != nil {
				return err
			}
			owner, repo, err := resolveOptionalRepo(rootOpts.repo, allRepos)
			if err != nil {
				return err
			}
			items, err := store.ListItems(rootDir, owner, repo, store.KindIssue, author)
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSON(items)
			}
			if len(items) == 0 {
				fmt.Fprintln(os.Stdout, "No archived issues found.")
				return nil
			}
			render.PrintItemList(os.Stdout, items)
			return nil
		},
	}

	cmd.Flags().StringVar(&author, "author", "", "Filter archived issues by author")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output JSON")
	cmd.Flags().BoolVar(&allRepos, "all", false, "List across all archived repositories")
	_ = cmd.RegisterFlagCompletionFunc("author", func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		return completeArchivedAuthors(rootOpts, store.KindIssue, toComplete), cobra.ShellCompDirectiveNoFileComp
	})
	return cmd
}

func newIssueViewCmd(rootOpts *rootOpts) *cobra.Command {
	var showComments bool
	var asJSON bool
	var asMarkdown bool

	cmd := &cobra.Command{
		Use:   "view <number|url>",
		Short: "View an archived issue offline",
		Args:  cobra.ExactArgs(1),
		ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			if len(args) > 0 {
				return nil, cobra.ShellCompDirectiveNoFileComp
			}
			return completeArchivedNumbers(rootOpts, store.KindIssue, toComplete), cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			rootDir, err := store.ResolveRoot(rootOpts.dir)
			if err != nil {
				return err
			}
			owner, repo, num, err := resolveArchivedTarget(rootDir, rootOpts.repo, store.KindIssue, args[0])
			if err != nil {
				return err
			}
			item, err := store.LoadItem(rootDir, owner, repo, store.KindIssue, num)
			if err != nil {
				return fmt.Errorf("archived issue %s/%s#%d not found: %w", owner, repo, num, err)
			}
			if asJSON {
				return writeJSON(item)
			}
			if asMarkdown {
				fmt.Fprint(os.Stdout, render.BuildMarkdownReport(item))
				return nil
			}
			return render.PrintItemView(os.Stdout, item, showComments)
		},
	}

	cmd.Flags().BoolVarP(&showComments, "comments", "c", false, "Show full chronological comments and timeline")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output JSON")
	cmd.Flags().BoolVar(&asMarkdown, "md", false, "Output shareable Markdown report")
	return cmd
}
