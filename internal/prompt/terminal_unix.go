//go:build !windows

package prompt

import (
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	tea "github.com/charmbracelet/bubbletea"
	"golang.org/x/term"
)

func runTerminal(m *model, opts Options) (tea.Model, error) {
	in, inOK := opts.In.(*os.File)
	out, outOK := opts.Out.(*os.File)
	if !inOK || !outOK || !term.IsTerminal(int(in.Fd())) || !term.IsTerminal(int(out.Fd())) {
		return runStandardTerminal(m, opts)
	}
	state, err := term.MakeRaw(int(in.Fd()))
	if err != nil {
		return m, err
	}
	defer term.Restore(int(in.Fd()), state)
	fmt.Fprint(out, "\x1b[?25l\x1b[?2004h")
	defer fmt.Fprint(out, "\x1b[?2004l\x1b[?25h")
	w, h, _ := term.GetSize(int(out.Fd()))
	m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	screen := &inlineScreen{out: out, width: w, height: h}
	adapter := &inlineModel{model: m, screen: screen, control: opts.Control, measure: func() (int, int) {
		w, h, err := term.GetSize(int(out.Fd()))
		if err != nil {
			return screen.width, screen.height
		}
		return w, h
	}}
	adapter.Update(tea.WindowSizeMsg{Width: w, Height: h})
	if opts.Control != nil {
		opts.Control.resume()
		defer opts.Control.pause()
	}
	p := tea.NewProgram(adapter, tea.WithInput(in), tea.WithOutput(out), tea.WithoutRenderer())
	sizes, done := make(chan os.Signal, 1), make(chan struct{})
	signal.Notify(sizes, syscall.SIGWINCH)
	defer signal.Stop(sizes)
	defer close(done)
	go func() {
		for {
			select {
			case <-done:
				return
			case <-sizes:
				if w, h, err := term.GetSize(int(out.Fd())); err == nil {
					p.Send(tea.WindowSizeMsg{Width: w, Height: h})
				}
			}
		}
	}()
	_, err = p.Run()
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
