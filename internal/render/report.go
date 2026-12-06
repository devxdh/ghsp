package render

import (
	"fmt"
	"strings"
	"time"

	"github.com/devxdh/ghsp/internal/store"
)

// BuildMarkdownReport generates a clean, GitHub-browsable Markdown report
// from an archived PR or issue without ANSI escape codes.
func BuildMarkdownReport(item *store.ArchivedItem) string {
	var b strings.Builder

	title := strings.ReplaceAll(strings.TrimSpace(item.Title), "\n", " ")
	fmt.Fprintf(&b, "# %s (#%d)\n\n", title, item.Number)
	fmt.Fprintf(&b, "- **Repository:** `%s/%s`\n", item.Owner, item.Repo)
	fmt.Fprintf(&b, "- **Type:** `%s` | **State:** `%s`\n", item.Kind, item.State)
	fmt.Fprintf(&b, "- **Author:** `@%s` (%s)\n", item.Author, item.AuthorAssociation)
	fmt.Fprintf(&b, "- **Created:** `%s` | **Archived:** `%s`\n",
		item.CreatedAt.Format(time.RFC3339), item.ArchivedAt.Format(time.RFC3339))
	if item.URL != "" {
		fmt.Fprintf(&b, "- **Original URL:** %s\n", item.URL)
	}
	if len(item.Labels) > 0 {
		var names []string
		for _, l := range item.Labels {
			names = append(names, "`"+l.Name+"`")
		}
		fmt.Fprintf(&b, "- **Labels:** %s\n", strings.Join(names, ", "))
	}
	if item.Kind == store.KindPR {
		fmt.Fprintf(&b, "- **Branch:** `%s` -> `%s` (`%s`)\n", item.HeadRef, item.BaseRef, shortSHA(item.HeadSHA))
		if len(item.Checks) > 0 {
			passed, failed, other := summarizeChecks(item.Checks)
			fmt.Fprintf(&b, "- **Checks:** %d passed, %d failed, %d other\n", passed, failed, other)
		}
	}

	if len(item.Flags) > 0 {
		b.WriteString("\n## Red Flags\n\n")
		for _, f := range item.Flags {
			loc := ""
			if f.File != "" {
				loc = fmt.Sprintf(" (`%s`", f.File)
				if f.Line > 0 {
					loc += fmt.Sprintf(":%d", f.Line)
				}
				loc += ")"
			}
			fmt.Fprintf(&b, "- **[%s] `%s`**%s: %s\n", f.Severity, f.Rule, loc, f.Message)
		}
	}

	b.WriteString("\n## Description\n\n")
	if strings.TrimSpace(item.Body) == "" {
		b.WriteString("_No description provided._\n")
	} else {
		b.WriteString(strings.TrimRight(item.Body, "\n"))
		b.WriteString("\n")
	}

	if len(item.Assets) > 0 {
		b.WriteString("\n## Archived Assets\n\n")
		for _, a := range item.Assets {
			if a.Error != "" {
				fmt.Fprintf(&b, "- `%s` (failed: %s)\n", a.OriginalURL, a.Error)
			} else {
				fmt.Fprintf(&b, "- [`%s`](%s) (%d bytes, from `%s`)\n", a.LocalPath, a.LocalPath, a.SizeBytes, a.OriginalURL)
			}
		}
	}

	b.WriteString("\n## Timeline (Chronological)\n\n")
	if len(item.Timeline) == 0 {
		b.WriteString("_No comments or timeline events._\n")
		return b.String()
	}

	for _, ev := range item.Timeline {
		ts := ev.CreatedAt.Format(time.RFC3339)
		badges := buildPlainBadges(ev)
		switch ev.Kind {
		case store.EventComment:
			fmt.Fprintf(&b, "### `@%s` commented at `%s`%s\n\n", ev.Actor, ts, badges)
			writeBlock(&b, ev.Body)
		case store.EventReview:
			fmt.Fprintf(&b, "### `@%s` reviewed (`%s`) at `%s`%s\n\n", ev.Actor, ev.ReviewState, ts, badges)
			writeBlock(&b, ev.Body)
		case store.EventReviewComment:
			fmt.Fprintf(&b, "### `@%s` inline review on `%s:%d` at `%s`%s\n\n", ev.Actor, ev.Path, ev.Line, ts, badges)
			if ev.DiffHunk != "" {
				fmt.Fprintf(&b, "```diff\n%s\n```\n\n", strings.TrimRight(ev.DiffHunk, "\n"))
			}
			writeBlock(&b, ev.Body)
		case store.EventForcePush:
			fmt.Fprintf(&b, "- **[FORCE PUSH]** `@%s` at `%s`: `%s` -> `%s`\n",
				ev.Actor, ts, shortSHA(ev.BeforeCommit), shortSHA(ev.AfterCommit))
			if ev.BeforeMessage != "" || ev.AfterMessage != "" {
				fmt.Fprintf(&b, "  - before: %s\n  - after: %s\n", ev.BeforeMessage, ev.AfterMessage)
			}
			b.WriteString("\n")
		case store.EventCommit:
			fmt.Fprintf(&b, "- **[COMMIT]** `%s` by `%s` at `%s`: %s\n\n",
				shortSHA(ev.CommitOID), ev.Actor, ts, ev.Body)
		case store.EventEdit:
			fmt.Fprintf(&b, "### [EDITED: %s] `@%s` at `%s`\n\n", ev.Detail, ev.Actor, ts)
			if strings.TrimSpace(ev.Body) != "" {
				fmt.Fprintf(&b, "```diff\n%s\n```\n\n", strings.TrimRight(ev.Body, "\n"))
			}
		case store.EventStateChange:
			if ev.Detail != "" {
				fmt.Fprintf(&b, "- **[EVENT: %s]** `@%s` at `%s` (%s)\n\n", ev.Action, ev.Actor, ts, ev.Detail)
			} else {
				fmt.Fprintf(&b, "- **[EVENT: %s]** `@%s` at `%s`\n\n", ev.Action, ev.Actor, ts)
			}
		}
	}

	return b.String()
}

func writeBlock(b *strings.Builder, body string) {
	if strings.TrimSpace(body) == "" {
		return
	}
	b.WriteString(strings.TrimRight(body, "\n"))
	b.WriteString("\n\n")
}

func buildPlainBadges(ev store.TimelineEvent) string {
	var parts []string
	if ev.ActorType == "Bot" || strings.HasSuffix(ev.Actor, "[bot]") {
		parts = append(parts, "BOT")
	}
	if ev.IsOutdated {
		parts = append(parts, "OUTDATED")
	}
	if ev.IsMinimized {
		reason := ev.MinimizedReason
		if reason == "" {
			reason = "COLLAPSED"
		}
		parts = append(parts, "MINIMIZED:"+reason)
	}
	if ev.IsResolved {
		parts = append(parts, "RESOLVED")
	}
	if len(parts) == 0 {
		return ""
	}
	return " `[" + strings.Join(parts, " | ") + "]`"
}
