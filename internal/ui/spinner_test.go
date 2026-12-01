package ui

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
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

// A frame wider than the terminal wraps, and \r can't return past the wrap,
// so every redraw left a line behind (R5 #38: a document wait's 94-column
// frame at 80 columns). Each frame now fits: the hint goes first, then the
// message is cut.
func TestSpinnerFramesFitTheTerminal(t *testing.T) {
	const (
		msg  = "Processing document 6b0e173f4eb600496d834e02…"
		hint = "ctrl-c stops waiting, not the processing"
	)
	for _, c := range []struct {
		width      int
		want, not  []string
		cutMessage bool
	}{
		{width: 120, want: []string{msg, hint}},
		{width: 80, want: []string{msg + " 0s"}, not: []string{hint, "ctrl-c"}},
		{width: 30, want: []string{"Processing doc"}, not: []string{"ctrl-c"}, cutMessage: true},
	} {
		var out bytes.Buffer
		s := New(&out, Options{Decorate: true, Width: c.width}).Spin(&out, msg, hint)
		time.Sleep(3 * spinnerTick)
		s.Stop()
		frames := strings.Split(strings.TrimSuffix(out.String(), "\r\x1b[2K"), "\r\x1b[2K")
		for _, f := range frames[1:] {
			if w := ansi.StringWidth(f); w >= c.width {
				t.Errorf("width %d: a %d-column frame doesn't fit: %q", c.width, w, f)
			}
			if c.cutMessage && !strings.Contains(f, "… 0s") {
				t.Errorf("width %d: a cut message should end in …: %q", c.width, f)
			}
		}
		for _, w := range c.want {
			if !strings.Contains(out.String(), w) {
				t.Errorf("width %d: missing %q in %q", c.width, w, out.String())
			}
		}
		for _, n := range c.not {
			if strings.Contains(out.String(), n) {
				t.Errorf("width %d: %q should be dropped from %q", c.width, n, out.String())
			}
		}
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
