package ui

import (
	"io"
	"runtime"
	"strings"
	"testing"
)

const esc = "\x1b["

// colored returns a UI that emits color at a fixed depth, whatever the
// environment the test runs in.
func colored(t *testing.T, colorterm string, decorate bool) *UI {
	t.Helper()
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("COLORTERM", colorterm)
	return New(io.Discard, Options{Color: true, Decorate: decorate})
}

func TestPlainEmitsTheTextAndNothingElse(t *testing.T) {
	u := Plain()
	for name, render := range map[string]func(string) string{
		"Accent": u.Accent, "Muted": u.Muted, "Subtle": u.Subtle, "Bold": u.Bold,
		"Success": u.Success, "Warning": u.Warning, "Error": u.Error,
	} {
		if got := render("proj_123"); got != "proj_123" {
			t.Errorf("%s = %q, want the text unchanged", name, got)
		}
	}
}

func TestAccentIsVoiceflowBlueAtTrueColor(t *testing.T) {
	got := colored(t, "truecolor", false).Accent("proj_123")
	// #397DFF is rgb(57, 125, 255). termenv emits red as 56: it converts the
	// hex through floats and truncates instead of rounding. One step in 255 is
	// invisible, so this asserts the channels it renders exactly.
	if !strings.Contains(got, esc+"38;2;5") || !strings.Contains(got, ";125;255m") || !strings.Contains(got, "proj_123") {
		t.Fatalf("Accent = %q, want #397DFF as a 24-bit foreground", got)
	}
}

func TestAccentDownsamplesWithoutTrueColor(t *testing.T) {
	got := colored(t, "", false).Accent("proj_123")
	if !strings.Contains(got, esc+"38;5;") {
		t.Fatalf("Accent = %q, want a 256-color foreground on a 256-color terminal", got)
	}
}

func TestStateColorsUseTheTerminalsOwnPalette(t *testing.T) {
	u := colored(t, "truecolor", false)
	for name, c := range map[string]struct {
		render func(string) string
		sgr    string
	}{
		"Success": {u.Success, esc + "32m"},
		"Warning": {u.Warning, esc + "33m"},
		"Error":   {u.Error, esc + "31m"},
		"Subtle":  {u.Subtle, esc + "90m"},
	} {
		if got := c.render("x"); !strings.HasPrefix(got, c.sgr) {
			t.Errorf("%s = %q, want the ANSI color %q, not a fixed RGB value", name, got, c.sgr)
		}
	}
}

func TestMutedIsFaintNotAFixedGray(t *testing.T) {
	if got := colored(t, "truecolor", false).Muted("v0.2.349"); !strings.HasPrefix(got, esc+"2m") {
		t.Fatalf("Muted = %q, want the faint attribute", got)
	}
}

func TestStylingNeverCrossesANewline(t *testing.T) {
	got := colored(t, "truecolor", false).Error("first\n\nsecond")
	lines := strings.Split(got, "\n")
	if len(lines) != 3 {
		t.Fatalf("Error = %q, want three lines", got)
	}
	if lines[1] != "" {
		t.Errorf("empty line = %q, want it left empty", lines[1])
	}
	for _, i := range []int{0, 2} {
		if !strings.HasPrefix(lines[i], esc) || !strings.HasSuffix(lines[i], esc+"0m") {
			t.Errorf("line %d = %q, want it to open and close its own style", i, lines[i])
		}
	}
}

func TestForcedColorSurvivesATerminalWithNoColorSupport(t *testing.T) {
	t.Setenv("TERM", "dumb")
	t.Setenv("COLORTERM", "")
	got := New(io.Discard, Options{Color: true}).Error("x")
	if !strings.HasPrefix(got, esc+"31m") {
		t.Fatalf("Error = %q, want basic ANSI red when color was asked for", got)
	}
}

func TestGlyphsFallBackToASCIIWhenNotDecorating(t *testing.T) {
	u := Plain()
	for g := Action; g <= Empty; g++ {
		got := u.Glyph(g)
		if got == "" {
			t.Errorf("glyph %d has no ASCII stand-in", g)
		}
		for _, r := range got {
			if r > 127 {
				t.Errorf("glyph %d stand-in %q is not ASCII", g, got)
			}
		}
	}
}

func TestEveryGlyphHasASymbol(t *testing.T) {
	u := New(io.Discard, Options{Decorate: true})
	seen := map[string]Glyph{}
	for g := Action; g <= Empty; g++ {
		s := u.Glyph(g)
		if s == "" {
			t.Errorf("glyph %d has no symbol", g)
		}
		if prev, dup := seen[s]; dup {
			t.Errorf("glyphs %d and %d share %q; each symbol means one thing", prev, g, s)
		}
		seen[s] = g
	}
}

func TestActionMatchesClaudeCodePerPlatform(t *testing.T) {
	want := "●"
	if runtime.GOOS == "darwin" {
		want = "⏺"
	}
	if got := Action.Symbol(); got != want {
		t.Fatalf("Action = %q on %s, want %q", got, runtime.GOOS, want)
	}
}

func TestStatusUsesWordsWhenNotDecorating(t *testing.T) {
	u := Plain()
	for kind, want := range map[Status]string{
		StatusInfo:   "Published v12",
		StatusDone:   "Published v12",
		StatusWarn:   "Warning: Published v12",
		StatusFailed: "Error: Published v12",
	} {
		if got := u.Status(kind, "Published v12"); got != want {
			t.Errorf("Status(%d) = %q, want %q", kind, got, want)
		}
	}
}

func TestStatusLeadsWithTheKindsGlyphWhenDecorating(t *testing.T) {
	u := New(io.Discard, Options{Decorate: true})
	for kind, want := range map[Status]string{
		StatusInfo:   Action.Symbol() + " Published v12",
		StatusDone:   "✓ Published v12",
		StatusWarn:   "⚠ Published v12",
		StatusFailed: "✗ Published v12",
	} {
		if got := u.Status(kind, "Published v12"); got != want {
			t.Errorf("Status(%d) = %q, want %q", kind, got, want)
		}
	}
}

func TestStatusColorsOnlyTheGlyph(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("COLORTERM", "truecolor")
	got := New(io.Discard, Options{Color: true, Decorate: true}).Status(StatusFailed, "Couldn't reach the API")
	if !strings.HasPrefix(got, esc+"31m✗"+esc+"0m ") || !strings.HasSuffix(got, " Couldn't reach the API") {
		t.Fatalf("Status = %q, want a red glyph followed by the message in the default color", got)
	}
}
