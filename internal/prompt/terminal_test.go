package prompt

import (
	"bytes"
	tea "github.com/charmbracelet/bubbletea"
	"strings"
	"testing"
)

func TestInlinePaintParksAtTopAndDoesNotSwitchOrEraseHistory(t *testing.T) {
	var out bytes.Buffer
	screen := inlineScreen{out: &out, width: 80, height: 24}
	screen.draw("first\ninput\nfooter")
	for _, bad := range []string{"\x1b[?1049", "\x1b[H", "\x1b[2J"} {
		if strings.Contains(out.String(), bad) {
			t.Fatalf("paint destroys native history: %q", out.String())
		}
	}
	if !strings.Contains(out.String(), "\x1b[2A") || !strings.Contains(out.String(), "\x1b[?7l") {
		t.Fatal("frame must finish at its first row without wrapping")
	}
	out.Reset()
	screen.draw("first\ninput\nfooter")
	if out.Len() != 0 {
		t.Fatal("unchanged frame repainted")
	}
	screen.width = 40
	screen.draw("first\ninput\nfooter")
	if strings.Contains(out.String(), "\x1b[H") {
		t.Fatal("resize must erase from its tracked cursor, not viewport origin")
	}
	out.Reset()
	screen.finish("❯ version\n")
	if strings.Contains(out.String(), "\x1b[A") || !strings.Contains(out.String(), "❯ version\r\n") {
		t.Fatal("command echo must replace the live prompt inline")
	}
}

func TestShortTerminalRetainsInputAndSelectedCompletion(t *testing.T) {
	for _, height := range []int{2, 4, 5, 8, 24} {
		m := testModel().press(slash)
		adapter := &inlineModel{model: m, screen: &inlineScreen{width: 80, height: height}}
		adapter.Update(tea.WindowSizeMsg{Width: 80, Height: height})
		for i := 0; i < 12; i++ {
			m.press(down)
			view := m.View()
			if len(strings.Split(view, "\n")) >= height || !strings.Contains(view, `Try "project list"`) {
				t.Fatalf("height %d loses input/overflows: %q", height, view)
			}
			if height >= 5 && !strings.Contains(view, m.suggestions[m.sel].Label) {
				t.Fatalf("height %d hides selection: %q", height, view)
			}
		}
	}
}
