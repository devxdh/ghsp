package render

import (
	"bytes"
	"strings"
	"testing"
)

func TestSanitizeTerminal(t *testing.T) {
	dirty := "hello \x1b[31mred\x1b[0m \x1b]8;;https://evil.com\x07click\x1b]8;;\x07\rworld\n\tok"
	got := SanitizeTerminal(dirty)
	if strings.Contains(got, "\x1b") || strings.Contains(got, "\r") {
		t.Fatalf("expected ANSI/control chars stripped, got %q", got)
	}
	if !strings.Contains(got, "hello red clickworld\n\tok") {
		t.Fatalf("unexpected sanitized output: %q", got)
	}
}

func TestRenderBodySelectiveStyling(t *testing.T) {
	var buf bytes.Buffer
	s := styler{color: true}
	body := "Plain message prose should stay simple. See #2307 and https://example.com with `npm test` by @devxdh."
	renderBody(&buf, s, body, 120)
	out := buf.String()

	if !strings.Contains(out, "\x1b[1;36m#2307\x1b[0m") {
		t.Fatalf("expected #2307 highlighted, got %q", out)
	}
	if !strings.Contains(out, "\x1b[4;36mhttps://example.com\x1b[0m") {
		t.Fatalf("expected URL highlighted, got %q", out)
	}
	if !strings.Contains(out, "\x1b[36m@devxdh\x1b[0m") {
		t.Fatalf("expected @mention highlighted, got %q", out)
	}
	if !strings.Contains(out, "Plain message prose should stay simple.") {
		t.Fatalf("expected plain prose to remain uncolored, got %q", out)
	}
}
