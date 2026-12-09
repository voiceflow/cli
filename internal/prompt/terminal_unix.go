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
	fmt.Fprint(out, "\x1b[?25l\x1b[?2004h\x1b[?1002h\x1b[?1006h")
	defer fmt.Fprint(out, "\x1b[?1006l\x1b[?1002l\x1b[?2004l\x1b[?25h")
	w, h, _ := term.GetSize(int(out.Fd()))
	m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	alternate := true
	fmt.Fprint(out, "\x1b[?1049h")
	leaveScreen := func() {
		if alternate {
			fmt.Fprint(out, "\x1b[?1049l")
			alternate = false
		}
	}
	defer leaveScreen()
	clearNormal := false
	screen := &inlineScreen{out: out, width: w, height: h}
	adapter := &inlineModel{model: m, screen: screen, intro: opts.Intro, context: opts.Context, clear: func() {
		clearNormal = true
		if opts.Clear != nil {
			opts.Clear()
		}
	}, measure: func() (int, int) {
		w, h, err := term.GetSize(int(out.Fd()))
		if err != nil {
			return screen.width, screen.height
		}
		return w, h
	}}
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
	leaveScreen()
	if clearNormal {
		fmt.Fprint(out, "\x1b[3J\x1b[H\x1b[2J")
	}
	if !m.exited && strings.TrimSpace(m.line) != "" {
		fmt.Fprint(out, strings.ReplaceAll(m.View(), "\n", "\r\n"))
	}
	if err == nil {
		err = screen.err
	}
	return m, err
}
