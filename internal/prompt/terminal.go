package prompt

import (
	"fmt"
	"io"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/voiceflow/cli/internal/ui"
)

// Park at the FIRST row between paints. Reflowing and clipping terminals keep
// that cell anchored on resize; counting back from the old bottom row cannot.
// Completed output stays in the normal terminal buffer, never a transcript copy.
type inlineScreen struct {
	out                     io.Writer
	frame                   []string
	width, height           int
	err                     error
	clear                   bool
	paintWidth, paintHeight int
}

func (s *inlineScreen) draw(view string) {
	lines := strings.Split(view, "\n")
	lines = lines[:min(len(lines), max(s.height-1, 1))]
	for i, line := range lines {
		lines[i] = ansi.Truncate(line, max(s.width-1, 1), "")
	}
	first := 0
	full := s.clear || s.width != s.paintWidth || s.height != s.paintHeight
	if !full {
		for first < len(lines) && first < len(s.frame) && lines[first] == s.frame[first] {
			first++
		}
		if first == len(lines) && first == len(s.frame) {
			return
		}
	}
	var b strings.Builder
	b.WriteString("\x1b[?2026h\r")
	if s.clear {
		b.WriteString("\x1b[3J\x1b[H\x1b[2J")
		s.clear = false
	}
	// A stale-width frame racing a resize must clip, never create wrapped rows.
	b.WriteString("\x1b[?7l")
	if first > 0 {
		fmt.Fprintf(&b, "\x1b[%dB", first)
	}
	b.WriteString("\x1b[J\x1b[0m")
	for i := first; i < len(lines); i++ {
		if i > first {
			b.WriteString("\r\n")
		}
		b.WriteString(lines[i])
		b.WriteString("\x1b[K")
	}
	last := max(first, len(lines)-1)
	b.WriteByte('\r')
	if last > 0 {
		fmt.Fprintf(&b, "\x1b[%dA", last)
	}
	b.WriteString("\x1b[?7h\x1b[?2026l")
	if _, err := io.WriteString(s.out, b.String()); s.err == nil {
		s.err = err
	}
	s.frame, s.paintWidth, s.paintHeight = lines, s.width, s.height
}
func (s *inlineScreen) finish(echo string) {
	_, err := io.WriteString(s.out, "\x1b[?2026h\r\x1b[J\x1b[?7h"+strings.ReplaceAll(echo, "\n", "\r\n")+"\x1b[?2026l")
	if s.err == nil {
		s.err = err
	}
}

type inlineModel struct {
	model   *model
	screen  *inlineScreen
	measure func() (int, int)
	control *Controller
}

func (m *inlineModel) Init() tea.Cmd {
	if m.control != nil {
		return tea.Batch(m.model.Init(), m.control.next())
	}
	return m.model.Init()
}
func (m *inlineModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if request, ok := msg.(*controlRequest); ok {
		if m.model.input.Value() != "" || m.model.searching {
			request.reply <- "draft"
			return m, m.control.next()
		}
		m.model.setLine(request.Command)
		if request.Run {
			m.control.pause()
			m.model.line = request.Command
			_, cmd := m.model.quit(false)
			request.reply <- "accepted"
			return m, cmd
		}
		request.reply <- "accepted"
		return m, m.control.next()
	}
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		m.screen.width, m.screen.height = size.Width, size.Height
		msg = tea.WindowSizeMsg{Width: max(size.Width-1, 1), Height: max(size.Height-1, 1)}
	}
	if key, ok := msg.(tea.KeyMsg); ok && key.String() == "ctrl+l" {
		m.screen.clear = true
		return m, nil
	}
	_, cmd := m.model.Update(msg)
	if m.model.done && m.control != nil {
		m.control.pause()
	}
	return m, cmd
}
func (m *inlineModel) View() string {
	if m.measure != nil {
		w, h := m.measure()
		m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	}
	if !m.model.done {
		m.screen.draw(m.model.View())
	}
	return ""
}
func runStandardTerminal(m *model, opts Options) (tea.Model, error) {
	w, h := ui.TerminalWidth(opts.Out), ui.TerminalHeight(opts.Out)
	screen := &inlineScreen{out: opts.Out, width: w, height: h}
	adapter := &inlineModel{model: m, screen: screen, control: opts.Control}
	adapter.Update(tea.WindowSizeMsg{Width: w, Height: h})
	if opts.Control != nil {
		opts.Control.resume()
		defer opts.Control.pause()
	}
	_, err := tea.NewProgram(adapter, tea.WithInput(opts.In), tea.WithOutput(opts.Out), tea.WithoutRenderer()).Run()
	echo := ""
	if !m.exited && strings.TrimSpace(m.line) != "" {
		echo = m.View()
	}
	screen.finish(echo)
	if err == nil {
		err = screen.err
	}
	return m, err
}
