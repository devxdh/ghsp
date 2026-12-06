// Package render formats archived pull requests, issues, diffs, and Markdown reports for display.
package render

import (
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/cli/go-gh/v2/pkg/markdown"
	"github.com/cli/go-gh/v2/pkg/tableprinter"
	"github.com/cli/go-gh/v2/pkg/term"
	"github.com/devxdh/ghsp/internal/gh"
	"github.com/devxdh/ghsp/internal/store"
)

var (
	ansiEscRe     = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)|\x1b[@-Z\\-_]`)
	osc8LinkRe    = regexp.MustCompile("\x1b\\]8;[^;]*;[^\x07\x1b]*(?:\x07|\x1b\\\\)([^\x1b]+)\x1b\\]8;;(?:\x07|\x1b\\\\)")
	urlRe         = regexp.MustCompile(`https?://[^\s<>\)"']+`)
	hashtagRe     = regexp.MustCompile(`(^|[\s(])(#[a-zA-Z0-9_-]+)`)
	mentionRe     = regexp.MustCompile(`(^|[\s(])(@[a-zA-Z0-9-]+(?:\[bot\])?)`)
	inlineCodeRe  = regexp.MustCompile("`([^`\n]+)`")
	mdHeadingRe   = regexp.MustCompile(`^(#{1,6}\s+.+)$`)
)

type styler struct {
	color bool
}

func newStyler(t term.Term) styler {
	return styler{color: t.IsColorEnabled()}
}

func (s styler) wrap(code, text string) string {
	if !s.color || text == "" {
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}

func (s styler) bold(v string) string          { return s.wrap("1", v) }
func (s styler) dim(v string) string           { return s.wrap("2", v) }
func (s styler) red(v string) string           { return s.wrap("31", v) }
func (s styler) green(v string) string         { return s.wrap("32", v) }
func (s styler) yellow(v string) string        { return s.wrap("33", v) }
func (s styler) blue(v string) string          { return s.wrap("34", v) }
func (s styler) magenta(v string) string       { return s.wrap("35", v) }
func (s styler) cyan(v string) string          { return s.wrap("36", v) }
func (s styler) link(v string) string          { return s.wrap("4;36", v) }
func (s styler) boldRed(v string) string       { return s.wrap("1;31", v) }
func (s styler) boldGreen(v string) string     { return s.wrap("1;32", v) }
func (s styler) boldYellow(v string) string    { return s.wrap("1;33", v) }
func (s styler) boldMagenta(v string) string   { return s.wrap("1;35", v) }
func (s styler) boldCyan(v string) string      { return s.wrap("1;36", v) }

func (s styler) state(st string) string {
	switch strings.ToUpper(st) {
	case "OPEN":
		return s.boldGreen(st)
	case "MERGED":
		return s.boldMagenta(st)
	case "CLOSED":
		return s.boldRed(st)
	default:
		return s.bold(st)
	}
}

// SanitizeTerminal strips ANSI escape sequences and unsafe control characters
// from untrusted GitHub strings before printing to a terminal.
func SanitizeTerminal(in string) string {
	cleaned := ansiEscRe.ReplaceAllString(in, "")
	var b strings.Builder
	b.Grow(len(cleaned))
	for _, r := range cleaned {
		if r == '\n' || r == '\t' || !unicode.IsControl(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// PrintSearchResults renders GitHub search results in a gh-style table.
func PrintSearchResults(w io.Writer, results []gh.SearchResult) {
	t := term.FromEnv()
	s := newStyler(t)
	width, _, _ := t.Size()
	if width <= 0 {
		width = 120
	}
	tp := tableprinter.New(w, t.IsTerminalOutput(), width)
	tp.AddHeader([]string{"TYPE", "REPO", "NUMBER", "TITLE", "AUTHOR", "STATE", "LABELS"})
	for _, r := range results {
		kindStr := strings.ToUpper(string(r.Kind))
		if r.Kind == store.KindPR {
			kindStr = s.cyan(kindStr)
		} else {
			kindStr = s.blue(kindStr)
		}
		tp.AddField(kindStr)
		tp.AddField(SanitizeTerminal(fmt.Sprintf("%s/%s", r.Owner, r.Repo)))
		tp.AddField(s.bold(fmt.Sprintf("#%d", r.Number)))
		tp.AddField(SanitizeTerminal(r.Title))
		tp.AddField(s.cyan(SanitizeTerminal(r.Author)))
		tp.AddField(s.state(r.State))
		tp.AddField(s.yellow(SanitizeTerminal(strings.Join(r.Labels, ", "))))
		tp.EndRow()
	}
	_ = tp.Render()
}

// PrintItemList renders archived PRs or issues in a gh-style table.
func PrintItemList(w io.Writer, items []*store.ArchivedItem) {
	t := term.FromEnv()
	s := newStyler(t)
	width, _, _ := t.Size()
	if width <= 0 {
		width = 120
	}
	tp := tableprinter.New(w, t.IsTerminalOutput(), width)
	tp.AddHeader([]string{"NUMBER", "REPO", "TITLE", "AUTHOR", "STATE", "LABELS", "ARCHIVED"})
	for _, it := range items {
		var labels []string
		for _, l := range it.Labels {
			labels = append(labels, l.Name)
		}
		tp.AddField(s.bold(fmt.Sprintf("#%d", it.Number)))
		tp.AddField(SanitizeTerminal(fmt.Sprintf("%s/%s", it.Owner, it.Repo)))
		tp.AddField(SanitizeTerminal(it.Title))
		tp.AddField(s.cyan(SanitizeTerminal(it.Author)))
		tp.AddField(s.state(it.State))
		tp.AddField(s.yellow(SanitizeTerminal(strings.Join(labels, ", "))))
		tp.AddField(s.dim(it.ArchivedAt.Format("2006-01-02")))
		tp.EndRow()
	}
	_ = tp.Render()
}

// PrintItemView renders an archived PR or issue in gh CLI `view` style.
func PrintItemView(w io.Writer, item *store.ArchivedItem, showComments bool) error {
	t := term.FromEnv()
	s := newStyler(t)
	width, _, _ := t.Size()
	if width <= 0 {
		width = 100
	}

	fmt.Fprintf(w, "%s %s\n", s.bold(SanitizeTerminal(item.Title)), s.boldCyan(fmt.Sprintf("#%d", item.Number)))
	fmt.Fprintf(w, "%s • %s %s %s • %s\n",
		s.state(item.State),
		s.boldCyan("@"+SanitizeTerminal(item.Author)),
		s.dim("opened on"),
		s.dim(item.CreatedAt.Format(time.RFC3339)),
		s.dim("archived "+item.ArchivedAt.Format("2006-01-02 15:04:05 UTC")),
	)

	if len(item.Labels) > 0 {
		var names []string
		for _, l := range item.Labels {
			names = append(names, s.yellow(SanitizeTerminal(l.Name)))
		}
		fmt.Fprintf(w, "%s %s\n", s.dim("Labels:"), strings.Join(names, ", "))
	}
	if item.Kind == store.KindPR {
		fmt.Fprintf(w, "%s %s -> %s %s\n",
			s.dim("Branch:"),
			s.cyan(SanitizeTerminal(item.HeadRef)),
			s.cyan(SanitizeTerminal(item.BaseRef)),
			s.dim("("+shortSHA(item.HeadSHA)+")"),
		)
		if len(item.Checks) > 0 {
			passed, failed, other := summarizeChecks(item.Checks)
			fmt.Fprintf(w, "%s %s, %s, %s\n",
				s.dim("Checks:"),
				s.green(fmt.Sprintf("%d passed", passed)),
				s.red(fmt.Sprintf("%d failed", failed)),
				s.dim(fmt.Sprintf("%d other", other)),
			)
		}
	}

	if len(item.Flags) > 0 {
		fmt.Fprintln(w, "\n"+s.boldRed("--- FORENSIC RED FLAGS ---"))
		for _, f := range item.Flags {
			loc := ""
			if f.File != "" {
				if f.Line > 0 {
					loc = fmt.Sprintf(" (%s:%d)", SanitizeTerminal(f.File), f.Line)
				} else {
					loc = fmt.Sprintf(" (%s)", SanitizeTerminal(f.File))
				}
			}
			var sev string
			switch strings.ToUpper(f.Severity) {
			case "CRITICAL":
				sev = s.boldRed("[" + f.Severity + "]")
			case "HIGH":
				sev = s.boldYellow("[" + f.Severity + "]")
			default:
				sev = s.boldCyan("[" + f.Severity + "]")
			}
			fmt.Fprintf(w, "%s %s%s: %s\n", sev, s.bold(f.Rule), s.dim(loc), SanitizeTerminal(f.Message))
		}
	}

	fmt.Fprintln(w, s.dim("--"))
	if strings.TrimSpace(item.Body) == "" {
		fmt.Fprintln(w, s.dim("No description provided."))
	} else {
		renderBody(w, s, item.Body, width)
	}

	if len(item.Assets) > 0 {
		fmt.Fprintln(w, "\n"+s.dim("--"))
		fmt.Fprintf(w, "%s\n", s.bold(fmt.Sprintf("Archived Assets (%d):", len(item.Assets))))
		for _, a := range item.Assets {
			if a.Error != "" {
				fmt.Fprintf(w, "  - %s %s\n", s.link(SanitizeTerminal(a.OriginalURL)), s.red("(FAILED: "+SanitizeTerminal(a.Error)+")"))
			} else {
				fmt.Fprintf(w, "  - %s -> %s %s\n", s.link(SanitizeTerminal(a.OriginalURL)), s.green(a.LocalPath), s.dim(fmt.Sprintf("(%d bytes)", a.SizeBytes)))
			}
		}
	}

	if !showComments {
		return nil
	}

	fmt.Fprintln(w, "\n"+s.bold("=== TIMELINE & COMMENTS (CHRONOLOGICAL) ==="))
	if len(item.Timeline) == 0 {
		fmt.Fprintln(w, s.dim("No comments or timeline events."))
		return nil
	}

	for _, ev := range item.Timeline {
		printTimelineEvent(w, s, ev, width)
	}
	return nil
}

// PrintDiff renders a unified diff with colorized additions, deletions, and hunks.
func PrintDiff(w io.Writer, diffText string) {
	t := term.FromEnv()
	s := newStyler(t)
	safe := SanitizeTerminal(diffText)
	if !s.color {
		fmt.Fprint(w, safe)
		return
	}

	for _, line := range strings.Split(safe, "\n") {
		switch {
		case strings.HasPrefix(line, "diff --git "), strings.HasPrefix(line, "+++ "), strings.HasPrefix(line, "--- "), strings.HasPrefix(line, "index "):
			fmt.Fprintln(w, s.bold(line))
		case strings.HasPrefix(line, "@@ "):
			fmt.Fprintln(w, s.cyan(line))
		case strings.HasPrefix(line, "+"):
			fmt.Fprintln(w, s.green(line))
		case strings.HasPrefix(line, "-"):
			fmt.Fprintln(w, s.red(line))
		default:
			fmt.Fprintln(w, line)
		}
	}
}

func printTimelineEvent(w io.Writer, s styler, ev store.TimelineEvent, width int) {
	ts := s.dim(ev.CreatedAt.Format(time.RFC3339))
	badges := buildBadges(s, ev)
	actor := s.boldCyan("@" + SanitizeTerminal(ev.Actor))

	switch ev.Kind {
	case store.EventComment:
		fmt.Fprintf(w, "\n%s %s %s%s\n", actor, s.dim("commented at"), ts, badges)
		renderBody(w, s, ev.Body, width)

	case store.EventReview:
		stateStyled := s.state(ev.ReviewState)
		fmt.Fprintf(w, "\n%s %s [%s] %s %s%s\n", actor, s.dim("reviewed"), stateStyled, s.dim("at"), ts, badges)
		renderBody(w, s, ev.Body, width)

	case store.EventReviewComment:
		loc := s.bold(SanitizeTerminal(fmt.Sprintf("%s:%d", ev.Path, ev.Line)))
		fmt.Fprintf(w, "\n%s %s %s %s %s%s\n", actor, s.dim("inline review on"), loc, s.dim("at"), ts, badges)
		if ev.DiffHunk != "" {
			for _, l := range strings.Split(strings.TrimRight(SanitizeTerminal(ev.DiffHunk), "\n"), "\n") {
				switch {
				case strings.HasPrefix(l, "@@"):
					fmt.Fprintf(w, "  %s\n", s.cyan(l))
				case strings.HasPrefix(l, "+"):
					fmt.Fprintf(w, "  %s\n", s.green(l))
				case strings.HasPrefix(l, "-"):
					fmt.Fprintf(w, "  %s\n", s.red(l))
				default:
					fmt.Fprintf(w, "  %s\n", l)
				}
			}
		}
		renderBody(w, s, ev.Body, width)

	case store.EventForcePush:
		fmt.Fprintf(w, "\n%s %s %s %s: %s -> %s\n",
			s.boldRed("[FORCE PUSH]"),
			actor,
			s.dim("force-pushed at"),
			ts,
			s.yellow(shortSHA(ev.BeforeCommit)),
			s.yellow(shortSHA(ev.AfterCommit)),
		)
		if ev.BeforeMessage != "" || ev.AfterMessage != "" {
			fmt.Fprintf(w, "  %s %s\n  %s  %s\n", s.dim("before:"), SanitizeTerminal(ev.BeforeMessage), s.dim("after:"), SanitizeTerminal(ev.AfterMessage))
		}

	case store.EventCommit:
		fmt.Fprintf(w, "\n%s %s %s %s %s: %s\n",
			s.yellow("[COMMIT]"),
			s.bold(shortSHA(ev.CommitOID)),
			s.dim("by"),
			s.cyan(SanitizeTerminal(ev.Actor)),
			ts,
			SanitizeTerminal(ev.Body),
		)

	case store.EventEdit:
		fmt.Fprintf(w, "\n%s %s %s %s\n",
			s.boldYellow("[EDITED: "+SanitizeTerminal(ev.Detail)+"]"),
			actor,
			s.dim("at"),
			ts,
		)
		if strings.TrimSpace(ev.Body) != "" {
			for _, l := range strings.Split(strings.TrimRight(SanitizeTerminal(ev.Body), "\n"), "\n") {
				switch {
				case strings.HasPrefix(l, "@@"):
					fmt.Fprintf(w, "  %s\n", s.cyan(l))
				case strings.HasPrefix(l, "+"):
					fmt.Fprintf(w, "  %s\n", s.green(l))
				case strings.HasPrefix(l, "-"):
					fmt.Fprintf(w, "  %s\n", s.red(l))
				default:
					fmt.Fprintf(w, "  %s\n", l)
				}
			}
		}

	case store.EventStateChange:
		if ev.Detail != "" {
			fmt.Fprintf(w, "\n%s %s %s %s (%s)\n",
				s.magenta("[EVENT: "+ev.Action+"]"), actor, s.dim("at"), ts, SanitizeTerminal(ev.Detail))
		} else {
			fmt.Fprintf(w, "\n%s %s %s %s\n",
				s.magenta("[EVENT: "+ev.Action+"]"), actor, s.dim("at"), ts)
		}
	}
}

func buildBadges(s styler, ev store.TimelineEvent) string {
	var b []string
	if ev.ActorType == "Bot" || strings.HasSuffix(ev.Actor, "[bot]") {
		b = append(b, s.blue("BOT"))
	}
	if ev.IsOutdated {
		b = append(b, s.boldYellow("OUTDATED"))
	}
	if ev.IsMinimized {
		reason := ev.MinimizedReason
		if reason == "" {
			reason = "COLLAPSED"
		}
		b = append(b, s.boldRed("MINIMIZED:"+reason))
	}
	if ev.IsResolved {
		b = append(b, s.green("RESOLVED"))
	}
	if len(b) == 0 {
		return ""
	}
	return " [" + strings.Join(b, " | ") + "]"
}

// renderBody keeps plain message prose in the default terminal foreground while
// highlighting headings, fenced/inline code, URLs, hashtags/issue refs, and @mentions.
func renderBody(w io.Writer, s styler, body string, width int) {
	safe := SanitizeTerminal(body)
	if strings.TrimSpace(safe) == "" {
		return
	}

	// Normalize markdown wrapping cleanly without tinting plain prose.
	rendered, err := markdown.Render(safe, markdown.WithWrap(width), markdown.WithTheme("notty"))
	if err != nil {
		rendered = safe
	}
	rendered = strings.TrimRight(rendered, "\n")

	if !s.color {
		fmt.Fprintln(w, rendered)
		return
	}

	inCodeBlock := false
	for _, line := range strings.Split(rendered, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			inCodeBlock = !inCodeBlock
			fmt.Fprintln(w, s.dim(line))
			continue
		}
		if inCodeBlock {
			fmt.Fprintln(w, s.yellow(line))
			continue
		}
		if mdHeadingRe.MatchString(trimmed) {
			fmt.Fprintln(w, s.bold(line))
			continue
		}
		fmt.Fprintln(w, highlightInlineTokens(s, line))
	}
}

// highlightInlineTokens adds color only to code snippets, links, #refs, and @mentions
// so normal message text stays in the terminal's default color.
func highlightInlineTokens(s styler, line string) string {
	line = inlineCodeRe.ReplaceAllStringFunc(line, func(m string) string {
		return s.yellow(m)
	})
	// Normalize glamour OSC-8 hyperlinks into clean underlined cyan links first.
	line = osc8LinkRe.ReplaceAllStringFunc(line, func(m string) string {
		sub := osc8LinkRe.FindStringSubmatch(m)
		if len(sub) == 2 {
			return s.link(sub[1])
		}
		return m
	})
	// Highlight any remaining plain URLs not already wrapped in ANSI styling.
	if !strings.Contains(line, "\x1b[4;36m") {
		line = urlRe.ReplaceAllStringFunc(line, func(m string) string {
			return s.link(m)
		})
	}
	line = hashtagRe.ReplaceAllStringFunc(line, func(m string) string {
		sub := hashtagRe.FindStringSubmatch(m)
		if len(sub) == 3 {
			return sub[1] + s.boldCyan(sub[2])
		}
		return m
	})
	line = mentionRe.ReplaceAllStringFunc(line, func(m string) string {
		sub := mentionRe.FindStringSubmatch(m)
		if len(sub) == 3 {
			return sub[1] + s.cyan(sub[2])
		}
		return m
	})
	return line
}

func summarizeChecks(checks []store.CheckRun) (passed, failed, other int) {
	for _, c := range checks {
		switch strings.ToUpper(c.Conclusion) {
		case "SUCCESS", "NEUTRAL", "SKIPPED":
			passed++
		case "FAILURE", "TIMED_OUT", "ACTION_REQUIRED":
			failed++
		default:
			other++
		}
	}
	return passed, failed, other
}

func shortSHA(sha string) string {
	if len(sha) > 8 {
		return sha[:8]
	}
	return sha
}
