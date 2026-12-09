package prompt

import (
	"bytes"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestPromptPaintOwnsViewportAndNeverMovesThroughHistory(t *testing.T) {
	var out bytes.Buffer
	screen := inlineScreen{out: &out, width: 10, height: 24}
	screen.draw("1234567890\nabc\nfooter")
	out.Reset()
	screen.width = 8
	screen.height = 2
	screen.draw("short\nfooter")
	if !strings.Contains(out.String(), "\x1b[H\x1b[2J") || strings.Contains(out.String(), "\x1b[3A") {
		t.Fatalf("must redraw from viewport origin: %q", out.String())
	}
	out.Reset()
	screen.draw("short\nfooter")
	if out.Len() != 0 {
		t.Fatal("unchanged prompt repainted")
	}
}

func TestShortTerminalRetainsInputAndSelectedCompletion(t *testing.T) {
	for _, height := range []int{1, 2, 4, 5, 8} {
		m := testModel().press(slash)
		m.Update(tea.WindowSizeMsg{Width: 80, Height: height})
		for i := 0; i < 12; i++ {
			m.press(down)
			view := m.View()
			if len(strings.Split(view, "\n")) > height || !strings.Contains(view, `Try "project list"`) {
				t.Fatalf("height %d lost the input or exceeded its viewport: %q", height, view)
			}
			if height >= 4 && !strings.Contains(view, m.suggestions[m.sel].Label) {
				t.Fatalf("height %d hid the selected completion: %q", height, view)
			}
		}
	}
}
