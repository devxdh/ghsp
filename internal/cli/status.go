package cli

import (
	"fmt"
	"os"

	"github.com/devxdh/ghsp/internal/render"
	"github.com/devxdh/ghsp/internal/store"
	"github.com/spf13/cobra"
)

func newStatusCmd(rootOpts *rootOpts) *cobra.Command {
	var asJSON bool

	cmd := &cobra.Command{
		Use:     "status",
		Aliases: []string{"list"},
		Short:   "Show archive folder location and all locally saved PRs and issues",
		RunE: func(cmd *cobra.Command, args []string) error {
			rootDir, err := store.ResolveRoot(rootOpts.dir)
			if err != nil {
				return err
			}
			owner, repo, err := resolveOptionalRepo(rootOpts.repo, rootOpts.repo == "")
			if err != nil {
				return err
			}

			prs, err := store.ListItems(rootDir, owner, repo, store.KindPR, "")
			if err != nil {
				return err
			}
			issues, err := store.ListItems(rootDir, owner, repo, store.KindIssue, "")
			if err != nil {
				return err
			}

			all := append(prs, issues...)
			if asJSON {
				return writeJSON(map[string]any{
					"archive_dir": rootDir,
					"prs":         len(prs),
					"issues":      len(issues),
					"items":       all,
				})
			}

			flagged := 0
			for _, it := range all {
				if len(it.Flags) > 0 {
					flagged++
				}
			}

			fmt.Fprintf(os.Stdout, "Archive: %s\n", rootDir)
			fmt.Fprintf(os.Stdout, "Total:   %d PR(s), %d Issue(s), %d flagged\n\n", len(prs), len(issues), flagged)
			if len(all) == 0 {
				return nil
			}
			render.PrintItemList(os.Stdout, all)
			return nil
		},
	}

	cmd.Flags().BoolVar(&asJSON, "json", false, "Output JSON")
	return cmd
}
