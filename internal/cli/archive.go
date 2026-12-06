package cli

import (
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/cli/go-gh/v2/pkg/term"
	"github.com/devxdh/ghsp/internal/gh"
	"github.com/devxdh/ghsp/internal/render"
	"github.com/devxdh/ghsp/internal/scan"
	"github.com/devxdh/ghsp/internal/store"
	"github.com/spf13/cobra"
)

func newArchiveCmd(rootOpts *rootOpts) *cobra.Command {
	var prs []int
	var issues []int
	var author string
	var org string
	var listOnly bool

	cmd := &cobra.Command{
		Use:   "archive [url...]",
		Short: "Archive PRs, issues, or an author's activity locally",
		Example: `  ghsp archive -R owner/repo --pr 123 --issue 456
  ghsp archive https://github.com/owner/repo/pull/123
  ghsp archive -R owner/repo --author username
  ghsp archive --org myorg --author username`,
		RunE: func(cmd *cobra.Command, args []string) error {
			rootDir, err := store.ResolveRoot(rootOpts.dir)
			if err != nil {
				return err
			}
			client, err := gh.NewClient()
			if err != nil {
				return err
			}

			var targets []gh.Target
			for _, rawURL := range args {
				t, err := gh.ParseTargetURL(rawURL)
				if err != nil {
					return err
				}
				targets = append(targets, t)
			}

			if len(prs) > 0 || len(issues) > 0 {
				owner, repo, err := gh.ParseRepo(rootOpts.repo)
				if err != nil {
					return err
				}
				for _, n := range prs {
					targets = append(targets, gh.Target{Owner: owner, Repo: repo, Kind: store.KindPR, Number: n})
				}
				for _, n := range issues {
					targets = append(targets, gh.Target{Owner: owner, Repo: repo, Kind: store.KindIssue, Number: n})
				}
			}

			if author != "" {
				var owner, repo string
				if org == "" {
					owner, repo, err = gh.ParseRepo(rootOpts.repo)
					if err != nil {
						return err
					}
				}
				scope := org
				if scope == "" {
					scope = owner + "/" + repo
				}
				stopSearch := startSpinner(fmt.Sprintf("Searching %s for @%s...", scope, author))
				results, err := client.SearchByAuthor(owner, repo, org, author)
				stopSearch()
				if err != nil {
					return err
				}
				if len(results) == 0 {
					fmt.Fprintf(os.Stdout, "No PRs or issues found for author %q.\n", author)
					return nil
				}
				render.PrintSearchResults(os.Stdout, results)
				if listOnly {
					return nil
				}
				for _, r := range results {
					targets = append(targets, gh.Target{
						Owner: r.Owner, Repo: r.Repo, Kind: r.Kind, Number: r.Number,
					})
				}
			}

			if len(targets) == 0 {
				return fmt.Errorf("specify at least one URL, --pr, --issue, or --author")
			}

			targets = deduplicateTargets(targets)
			for _, t := range targets {
				if err := ArchiveTarget(client, rootDir, t); err != nil {
					return err
				}
			}
			return nil
		},
	}

	cmd.Flags().IntSliceVar(&prs, "pr", nil, "Pull request number(s) to archive")
	cmd.Flags().IntSliceVar(&issues, "issue", nil, "Issue number(s) to archive")
	cmd.Flags().StringVar(&author, "author", "", "Archive all PRs and issues by this author")
	cmd.Flags().StringVar(&org, "org", "", "Organization to search when using --author")
	cmd.Flags().BoolVar(&listOnly, "list-only", false, "Only list matching PRs/issues for --author without archiving")
	return cmd
}

// ArchiveTarget fetches a single PR or issue and persists it with assets, diffs, and red flags.
func ArchiveTarget(client *gh.Client, rootDir string, t gh.Target) error {
	itemDir := store.ItemDir(rootDir, t.Owner, t.Repo, t.Kind, t.Number)
	stop := startSpinner(fmt.Sprintf("Archiving %s/%s#%d...", t.Owner, t.Repo, t.Number))

	switch t.Kind {
	case store.KindPR:
		item, diffText, patchText, commitPatches, err := client.FetchPR(t.Owner, t.Repo, t.Number)
		if err != nil {
			stop()
			return err
		}
		if diffText != "" {
			if err := store.SaveFile(itemDir, "pr.diff", []byte(diffText)); err != nil {
				stop()
				return err
			}
		}
		if patchText != "" {
			if err := store.SaveFile(itemDir, "pr.patch", []byte(patchText)); err != nil {
				stop()
				return err
			}
		}
		for relPath, data := range commitPatches {
			if err := store.SaveFile(itemDir, relPath, data); err != nil {
				stop()
				return err
			}
		}
		mediaURLs := collectItemMedia(item)
		item.Assets = gh.DownloadAssets(itemDir, client.Token(), mediaURLs)
		item.Flags = scan.Analyze(item, diffText, commitPatches)

		if err := store.SaveItem(rootDir, item); err != nil {
			stop()
			return err
		}
		if err := store.SaveFile(itemDir, "report.md", []byte(render.BuildMarkdownReport(item))); err != nil {
			stop()
			return err
		}
		stop()
		fmt.Fprintf(os.Stdout, "Archived PR %s/%s#%d -> %s (flags: %d, assets: %d)\n",
			t.Owner, t.Repo, t.Number, itemDir, len(item.Flags), len(item.Assets))
		return nil

	case store.KindIssue:
		item, err := client.FetchIssue(t.Owner, t.Repo, t.Number)
		if err != nil {
			stop()
			return err
		}
		mediaURLs := collectItemMedia(item)
		item.Assets = gh.DownloadAssets(itemDir, client.Token(), mediaURLs)
		item.Flags = scan.Analyze(item, "")

		if err := store.SaveItem(rootDir, item); err != nil {
			stop()
			return err
		}
		if err := store.SaveFile(itemDir, "report.md", []byte(render.BuildMarkdownReport(item))); err != nil {
			stop()
			return err
		}
		stop()
		fmt.Fprintf(os.Stdout, "Archived Issue %s/%s#%d -> %s (labels: %d, assets: %d)\n",
			t.Owner, t.Repo, t.Number, itemDir, len(item.Labels), len(item.Assets))
		return nil

	default:
		stop()
		return fmt.Errorf("unknown item kind %q", t.Kind)
	}
}

// startSpinner shows a simple braille spinner on stderr while a network step runs.
// It does nothing when output is piped, and returns a stop function that clears the line.
func startSpinner(msg string) func() {
	if !term.FromEnv().IsTerminalOutput() {
		return func() {}
	}
	frames := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		ticker := time.NewTicker(80 * time.Millisecond)
		defer ticker.Stop()
		i := 0
		for {
			select {
			case <-done:
				fmt.Fprint(os.Stderr, "\r\033[K")
				return
			case <-ticker.C:
				fmt.Fprintf(os.Stderr, "\r\033[K%s %s", frames[i%len(frames)], msg)
				i++
			}
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() {
			close(done)
			wg.Wait()
		})
	}
}

// deduplicateTargets removes duplicate items so combining URLs, --pr, and --author
// flags never downloads the same PR or issue twice.
func deduplicateTargets(in []gh.Target) []gh.Target {
	seen := make(map[string]struct{}, len(in))
	var out []gh.Target
	for _, t := range in {
		key := fmt.Sprintf("%s/%s/%s/%d", t.Owner, t.Repo, t.Kind, t.Number)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, t)
	}
	return out
}

func collectItemMedia(item *store.ArchivedItem) []string {
	var all []string
	all = append(all, gh.ExtractMediaURLs(item.BodyHTML, item.Body)...)
	for _, ev := range item.Timeline {
		all = append(all, gh.ExtractMediaURLs(ev.BodyHTML, ev.Body)...)
	}
	return all
}
