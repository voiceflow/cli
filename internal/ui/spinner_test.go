package ui

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"
)

// A wait in steps says each on the same line, in place.
func TestSpinnerSaysEachStepOnOneLine(t *testing.T) {
	var out bytes.Buffer
	s := New(&out, Options{Decorate: true}).Spin(&out, "Compiling the draft…", "ctrl-c to cancel")
	time.Sleep(2 * spinnerTick)
	s.Say("Waiting for the agent…", "ctrl-c stops waiting")
	time.Sleep(2 * spinnerTick)
	s.Stop()
	got := out.String()
	first := strings.Index(got, "Compiling the draft… 0s · ctrl-c to cancel")
	second := strings.Index(got, "Waiting for the agent… 0s · ctrl-c stops waiting")
	if first < 0 || second < first || strings.Contains(got, "\n") {
		t.Errorf("want each step in turn, on one line:\n%q", got)
	}
}

func TestSpinnerDrawsThenErasesItsLine(t *testing.T) {
	var out bytes.Buffer
	s := New(&out, Options{Decorate: true}).Spin(&out, "Waiting for you…", "ctrl-c to cancel")
	if !s.Active() {
		t.Fatal("a spinner at a terminal should draw")
	}
	time.Sleep(3 * spinnerTick)
	s.Stop()
	s.Stop() // safe to call twice

	got := out.String()
	if !strings.Contains(got, "· Waiting for you… 0s · ctrl-c to cancel") {
		t.Errorf("first frame missing:\n%q", got)
	}
	if !strings.Contains(got, "✢ Waiting for you…") {
		t.Errorf("the glyph should animate:\n%q", got)
	}
	if !strings.HasSuffix(got, "\r\x1b[2K") {
		t.Errorf("Stop should leave the line erased, cursor at its start:\n%q", got)
	}
	if strings.Contains(got, "\n") {
		t.Errorf("a spinner never moves to a new line:\n%q", got)
	}
}

// DESIGN.md: never in a pipe.
func TestSpinnerOffATerminalDrawsNothing(t *testing.T) {
	var out bytes.Buffer
	s := New(&out, Options{Color: true}).Spin(&out, "Waiting", "")
	if s.Active() {
		t.Error("Active should be false off a terminal")
	}
	time.Sleep(2 * spinnerTick)
	s.Stop()
	if out.Len() != 0 {
		t.Errorf("wrote %q", out.String())
	}
}

func TestFormatElapsed(t *testing.T) {
	for d, want := range map[time.Duration]string{
		0: "0s", 999 * time.Millisecond: "0s", 12 * time.Second: "12s",
		65 * time.Second: "1m 05s", 10*time.Minute + 3*time.Second: "10m 03s",
	} {
		if got := formatElapsed(d); got != want {
			t.Errorf("formatElapsed(%s) = %q, want %q", d, got, want)
		}
	}
}

func TestUnder(t *testing.T) {
	u := New(&bytes.Buffer{}, Options{Decorate: true})
	if got, want := u.Under("first", "second"), "  ⎿ first\n    second"; got != want {
		t.Errorf("Under = %q, want %q", got, want)
	}
	if got := u.Under(); got != "" {
		t.Errorf("Under() = %q, want empty", got)
	}
}

func TestUntil(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for d, want := range map[time.Duration]string{
		-time.Minute: "now", 20 * time.Second: "now", 15 * time.Minute: "in 15m",
		2*time.Hour + 5*time.Minute: "in 2h 05m", 30 * time.Hour: "in 30h 00m",
	} {
		if got := Until(now.Add(d), now); got != want {
			t.Errorf("Until(+%s) = %q, want %q", d, got, want)
		}
	}
}

// SpinAfter stopped before its delay has drawn nothing, so it erases nothing.
func TestSpinAfterStoppedEarlyDrawsNothing(t *testing.T) {
	var out bytes.Buffer
	New(&out, Options{Decorate: true}).SpinAfter(&out, time.Second, "Listing…", "").Stop()
	if out.Len() != 0 {
		t.Errorf("got %q", out.String())
	}
}

// A spinner line that wraps can't be redrawn in place, so it fits one row:
// the hint goes first, then the message loses its end.
func TestFitSpinnerKeepsToOneRow(t *testing.T) {
	const msg, hint = "Query knowledge base document usage…", "ctrl-c to cancel"
	for _, c := range []struct {
		columns   int
		msg, hint string
	}{
		{100, msg, hint},
		{50, msg, ""},
		{30, "Query knowledge base d…", ""},
		{8, "", ""},
	} {
		gotMsg, gotHint := fitSpinner(c.columns, msg, "12s", hint)
		if gotMsg != c.msg || gotHint != c.hint {
			t.Errorf("%d columns: got %q, %q; want %q, %q", c.columns, gotMsg, gotHint, c.msg, c.hint)
		}
		line := "✻ " + gotMsg + " 12s"
		if gotHint != "" {
			line += " · " + gotHint
		}
		if w := lipgloss.Width(line); w > c.columns-1 && gotMsg != "" {
			t.Errorf("%d columns: %q is %d wide", c.columns, line, w)
		}
	}
}
