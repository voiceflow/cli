package prompt

import (
	"bytes"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestInlineScreenErasesThePhysicalRowsAfterReflow(t *testing.T) {
	var out bytes.Buffer
	screen := inlineScreen{out: &out, width: 10, height: 24}
	screen.draw("1234567890\nabc\nfooter")
	out.Reset()
	screen.width = 8
	screen.draw("short\nabc\nfooter")
	if !strings.Contains(out.String(), "\x1b[3A\x1b[J") {
		t.Fatalf("the old top row wraps into two rows; all four physical rows must be replaced: %q", out.String())
	}
	out.Reset()
	screen.draw("short\nabc\nfooter")
	if out.Len() != 0 {
		t.Fatal("an unchanged prompt must not repaint")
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
