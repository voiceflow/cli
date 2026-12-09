package ui

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

func sampleBanner() Banner {
	return Banner{
		Product: "Voiceflow CLI",
		Version: "1.2.3",
		Account: Line{Kind: StatusDone, Text: "Using the access token in ~/.config/vf/config.yaml"},
		Sections: []Section{
			{Heading: "Get started", Tips: []Tip{
				{Command: "vf workspace list", Does: "your workspaces"},
				{Command: "vf explore", Does: "browse every command"},
				{Command: "vf docs search <topic>", Does: "search the docs"},
			}},
			{Heading: "In a coding agent", Note: "Claude Code, Cursor and Codex get agent mode automatically: TOON output and structured errors."},
		},
	}
}

func bannerPlain() *UI { return New(&bytes.Buffer{}, Options{Decorate: true}) }

func bannerColored() *UI { return New(&bytes.Buffer{}, Options{Color: true, Decorate: true}) }

func TestFittedBannerNeverWrapsOrConsumesTheInputSpace(t *testing.T) {
	for _, u := range []*UI{bannerPlain(), bannerColored()} {
		for _, width := range []int{2, 20, 39, 40, 60, 80, 86, 87, 99, 100, 140} {
			for _, height := range []int{0, 1, 2, 6, 24, 36} {
				view := u.FittedBanner(sampleBanner(), width, height)
				if view == "" {
					continue
				}
				lines := strings.Split(view, "\n")
				if len(lines) > height {
					t.Fatalf("%dx%d: banner uses %d rows", width, height, len(lines))
				}
				for _, line := range lines {
					if lipgloss.Width(line) > width {
						t.Fatalf("%dx%d: overflowing banner row %q", width, height, line)
					}
				}
			}
		}
		full := u.FittedBanner(sampleBanner(), 100, 36)
		for _, line := range Wordmark {
			if !strings.Contains(full, line) {
				t.Fatalf("full welcome lost wordmark row %q", line)
			}
		}
	}
}

// The box only reads as a box if every row is exactly as wide as the border,
// with or without the escape codes, at any terminal width.
func TestBannerClosesAtEveryWidth(t *testing.T) {
	for _, u := range map[string]*UI{"plain": bannerPlain(), "color": bannerColored()} {
		for _, width := range []int{20, 40, 48, 49, 60, 77, 78, 80, 100, 140} {
			want := min(max(width, bannerMinWidth), bannerMaxWidth)
			lines := strings.Split(u.Banner(sampleBanner(), width), "\n")
			for i, line := range lines {
				if got := lipgloss.Width(line); got != want {
					t.Errorf("width %d, color %v: line %d is %d columns, want %d:\n%s", width, u.Colored(), i, got, want, line)
				}
			}
			plain := stripped(lines)
			if !strings.HasPrefix(plain[0], "╭─ Voiceflow CLI v1.2.3 ─") || !strings.HasSuffix(plain[0], "╮") {
				t.Errorf("width %d: top border %q", width, plain[0])
			}
			last := plain[len(plain)-1]
			if !strings.HasPrefix(last, "╰─") || !strings.HasSuffix(last, "╯") {
				t.Errorf("width %d: bottom border %q", width, last)
			}
			for _, line := range plain[1 : len(plain)-1] {
				if !strings.HasPrefix(line, "│") || !strings.HasSuffix(line, "│") {
					t.Errorf("width %d: side border missing on %q", width, line)
				}
			}
		}
	}
}

func TestBannerLayoutFollowsWidth(t *testing.T) {
	cases := []struct {
		width                int
		twoColumns, wordmark bool
	}{
		{100, true, true},
		{80, true, true},
		{78, true, true},
		{77, false, true},
		{49, false, true},
		{48, false, false},
	}
	for _, c := range cases {
		out := stripped(strings.Split(bannerPlain().Banner(sampleBanner(), c.width), "\n"))
		text := strings.Join(out, "\n")
		if got := strings.Contains(text, Wordmark[1]); got != c.wordmark {
			t.Errorf("width %d: wordmark shown = %v, want %v", c.width, got, c.wordmark)
		}
		// In two columns the right column starts beside the wordmark's top row.
		besideWordmark := strings.Contains(out[2], "Get started")
		if besideWordmark != c.twoColumns {
			t.Errorf("width %d: two columns = %v, want %v\n%s", c.width, besideWordmark, c.twoColumns, text)
		}
	}
}

// Tips share one command column while every one fits on its row, and drop
// what they do onto the next row when one does not.
func TestBannerTipsAlignOrStack(t *testing.T) {
	wide := stripped(strings.Split(bannerPlain().Banner(sampleBanner(), 100), "\n"))
	row := find(t, wide, "vf explore")
	if !strings.Contains(row, "vf explore              browse every command") {
		t.Errorf("at 100 columns the tip should sit on one aligned row: %q", row)
	}

	narrow := stripped(strings.Split(bannerPlain().Banner(sampleBanner(), 80), "\n"))
	for i, line := range narrow {
		if strings.Contains(line, "vf explore") {
			if strings.Contains(line, "browse every command") {
				t.Errorf("at 80 columns the description should drop to the next row: %q", line)
			}
			if !strings.Contains(narrow[i+1], "  browse every command") {
				t.Errorf("at 80 columns the description should follow, indented: %q", narrow[i+1])
			}
			return
		}
	}
	t.Fatal("no vf explore row at 80 columns")
}

func TestBannerColorRoles(t *testing.T) {
	out := bannerColored().Banner(sampleBanner(), 100)
	accent := bannerColored().Accent("vf explore")
	if !strings.Contains(out, accent) {
		t.Errorf("commands should be in Accent")
	}
	if !strings.Contains(out, bannerColored().Bold("Get started")) {
		t.Errorf("headings should be bold")
	}
	if !strings.Contains(out, bannerColored().Success(Done.Symbol())) {
		t.Errorf("the account line should carry a green ✓")
	}
	if strings.Contains(bannerPlain().Banner(sampleBanner(), 100), "\x1b[") {
		t.Errorf("no escape codes without color")
	}
}

// A title that does not fit is dropped rather than breaking the border.
func TestBannerTitleTooLongForBorder(t *testing.T) {
	b := sampleBanner()
	b.Product = strings.Repeat("x", 60)
	top := strings.Split(bannerPlain().Banner(b, 40), "\n")[0]
	if top != "╭"+strings.Repeat("─", 38)+"╮" {
		t.Errorf("top border = %q", top)
	}
}

func TestWrap(t *testing.T) {
	cases := []struct {
		in    string
		width int
		want  []string
	}{
		{"", 10, nil},
		{"one two three", 7, []string{"one two", "three"}},
		{"supercalifragilistic word", 5, []string{"supercalifragilistic", "word"}},
		{"  spaced   out  ", 20, []string{"spaced out"}},
	}
	for _, c := range cases {
		if got := wrap(c.in, c.width); fmt.Sprint(got) != fmt.Sprint(c.want) {
			t.Errorf("wrap(%q, %d) = %q, want %q", c.in, c.width, got, c.want)
		}
	}
}

func TestWordmarkWidth(t *testing.T) {
	// The layout thresholds in Banner's doc comment assume this width.
	if w := blockWidth(Wordmark); w != 43 {
		t.Errorf("wordmark is %d columns wide; update the thresholds in Banner's doc comment", w)
	}
}

func stripped(lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = stripANSI(l)
	}
	return out
}

func stripANSI(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '[' {
			i += 2
			for i < len(s) && (s[i] < 0x40 || s[i] > 0x7e) {
				i++
			}
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func find(t *testing.T, lines []string, needle string) string {
	t.Helper()
	for _, l := range lines {
		if strings.Contains(l, needle) {
			return l
		}
	}
	t.Fatalf("no line contains %q", needle)
	return ""
}
