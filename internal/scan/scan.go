package scan

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/devxdh/ghsp/internal/store"
)

const (
	maxLineLength      = 300
	maxWhitespaceRun   = 40
	snippetPreviewSize = 80
)

// Analyze runs the 3 lightweight forensic checks on an archived item, its PR diff,
// and any archived commit/force-push patches:
// 1. Long added lines (>300 chars) or >40 consecutive spaces/tabs (off-screen hiding).
// 2. Invisible or BiDi override Unicode characters (Trojan Source / zero-width).
// 3. Suppression correlation: force_push + outdated/minimized bot warning.
func Analyze(item *store.ArchivedItem, diffText string, extraPatches ...map[string][]byte) []store.RedFlag {
	var flags []store.RedFlag
	flags = append(flags, scanDiff(diffText, "")...)
	for _, m := range extraPatches {
		for name, data := range m {
			flags = append(flags, scanDiff(string(data), name)...)
		}
	}
	flags = append(flags, scanUnicodeInText("item.body", item.Body)...)
	flags = append(flags, scanSuppression(item)...)
	return flags
}

func scanDiff(diffText, sourcePrefix string) []store.RedFlag {
	if diffText == "" {
		return nil
	}
	var flags []store.RedFlag
	currentFile := sourcePrefix
	lineNum := 0

	for _, rawLine := range strings.Split(diffText, "\n") {
		if strings.HasPrefix(rawLine, "+++ b/") {
			name := strings.TrimPrefix(rawLine, "+++ b/")
			if sourcePrefix != "" {
				currentFile = sourcePrefix + ":" + name
			} else {
				currentFile = name
			}
			lineNum = 0
			continue
		}
		if strings.HasPrefix(rawLine, "@@ ") {
			continue
		}
		if !strings.HasPrefix(rawLine, "+") || strings.HasPrefix(rawLine, "+++") {
			continue
		}
		lineNum++
		added := strings.TrimPrefix(rawLine, "+")
		runeLen := utf8.RuneCountInString(added)
		wsRun := maxConsecutiveWS(added)

		if runeLen > maxLineLength || wsRun > maxWhitespaceRun {
			flags = append(flags, store.RedFlag{
				Severity: "HIGH",
				Rule:     "whitespace-obfuscation",
				Message:  fmt.Sprintf("added line is %d chars with %d consecutive spaces/tabs (possible off-screen diff hiding)", runeLen, wsRun),
				File:     currentFile,
				Line:     lineNum,
				Snippet:  truncate(strings.TrimSpace(added), snippetPreviewSize),
			})
		}

		for _, f := range scanUnicodeInText(currentFile, added) {
			f.Line = lineNum
			flags = append(flags, f)
		}
	}
	return flags
}

func scanUnicodeInText(location, text string) []store.RedFlag {
	for _, r := range text {
		if isSuspiciousRune(r) {
			return []store.RedFlag{{
				Severity: "HIGH",
				Rule:     "invisible-bidi-unicode",
				Message:  fmt.Sprintf("contains invisible or BiDi override rune U+%04X", r),
				File:     location,
			}}
		}
	}
	return nil
}

func scanSuppression(item *store.ArchivedItem) []store.RedFlag {
	var hasForcePush bool
	var suppressedBots []string

	for _, ev := range item.Timeline {
		if ev.Kind == store.EventForcePush {
			hasForcePush = true
		}
		isBot := ev.ActorType == "Bot" || strings.HasSuffix(ev.Actor, "[bot]")
		if isBot && (ev.IsMinimized || ev.IsOutdated) {
			suppressedBots = append(suppressedBots, ev.Actor)
		}
	}

	if hasForcePush && len(suppressedBots) > 0 {
		return []store.RedFlag{{
			Severity: "CRITICAL",
			Rule:     "force-push-bot-suppression",
			Message:  fmt.Sprintf("PR has force-push event(s) alongside outdated/collapsed bot warning(s) from: %s", strings.Join(unique(suppressedBots), ", ")),
		}}
	}
	return nil
}

func isSuspiciousRune(r rune) bool {
	switch {
	case r >= 0x202A && r <= 0x202E: // BiDi embeddings/overrides
		return true
	case r >= 0x2066 && r <= 0x2069: // BiDi isolates
		return true
	case r == 0x200B || r == 0x200C || r == 0x200D || r == 0xFEFF: // Zero-width chars
		return true
	default:
		return false
	}
}

func maxConsecutiveWS(s string) int {
	best, cur := 0, 0
	for _, r := range s {
		if r == ' ' || r == '\t' {
			cur++
			if cur > best {
				best = cur
			}
		} else {
			cur = 0
		}
	}
	return best
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}

func unique(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	var out []string
	for _, s := range in {
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}
