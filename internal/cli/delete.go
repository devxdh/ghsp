package cli

import (
	"fmt"
	"os"

	"github.com/devxdh/ghsp/internal/gh"
	"github.com/devxdh/ghsp/internal/store"
	"github.com/spf13/cobra"
)

func newDeleteCmd(rootOpts *rootOpts) *cobra.Command {
	var prs []int
	var issues []int
	var all bool

	cmd := &cobra.Command{
		Use:     "delete [url...]",
		Aliases: []string{"rm"},
		Short:   "Delete locally archived PRs, issues, or repos",
		Example: `  ghsp delete -R owner/repo --pr 123
  ghsp delete -R owner/repo --issue 456
  ghsp delete https://github.com/owner/repo/pull/123
  ghsp delete -R owner/repo
  ghsp delete --all`,
		RunE: func(cmd *cobra.Command, args []string) error {
			rootDir, err := store.ResolveRoot(rootOpts.dir)
			if err != nil {
				return err
			}

			if all {
				if err := store.DeleteAll(rootDir); err != nil {
					return err
				}
				fmt.Fprintf(os.Stdout, "Deleted all local archives in %s\n", rootDir)
				return nil
			}

			for _, rawURL := range args {
				t, err := gh.ParseTargetURL(rawURL)
				if err != nil {
					return err
				}
				if err := store.DeleteItem(rootDir, t.Owner, t.Repo, t.Kind, t.Number); err != nil {
					return err
				}
				fmt.Fprintf(os.Stdout, "Deleted archived %s %s/%s#%d\n", t.Kind, t.Owner, t.Repo, t.Number)
			}
			if len(args) > 0 && len(prs) == 0 && len(issues) == 0 {
				return nil
			}

			owner, repo, err := gh.ParseRepo(rootOpts.repo)
			if err != nil {
				return err
			}

			if len(prs) == 0 && len(issues) == 0 {
				if err := store.DeleteRepo(rootDir, owner, repo); err != nil {
					return err
				}
				fmt.Fprintf(os.Stdout, "Deleted all archives for %s/%s\n", owner, repo)
				return nil
			}

			for _, n := range prs {
				if err := store.DeleteItem(rootDir, owner, repo, store.KindPR, n); err != nil {
					return err
				}
				fmt.Fprintf(os.Stdout, "Deleted archived PR %s/%s#%d\n", owner, repo, n)
			}
			for _, n := range issues {
				if err := store.DeleteItem(rootDir, owner, repo, store.KindIssue, n); err != nil {
					return err
				}
				fmt.Fprintf(os.Stdout, "Deleted archived Issue %s/%s#%d\n", owner, repo, n)
			}
			return nil
		},
	}

	cmd.Flags().IntSliceVar(&prs, "pr", nil, "Archived pull request number(s) to delete")
	cmd.Flags().IntSliceVar(&issues, "issue", nil, "Archived issue number(s) to delete")
	cmd.Flags().BoolVar(&all, "all", false, "Delete all local archives")
	return cmd
}
