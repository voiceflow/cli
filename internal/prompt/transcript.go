package prompt

import (
	"io"
	"strings"
	"sync"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/vt"
)

// Transcript contains completed command output only. Editable prompts and
// menus never enter it. The normal terminal retains the real command stream;
// Read shows a bounded, reflowable view of that stream on its alternate screen.
type Transcript struct {
	lines   []string
	width   int
	wrapped []string
}

const transcriptLimit = 3000

func (t *Transcript) Clear() { t.lines = nil; t.wrapped = nil }

func (t *Transcript) Append(text string) {
	t.wrapped = nil
	t.lines = append(t.lines, strings.Split(strings.TrimSuffix(text, "\n"), "\n")...)
	if len(t.lines) > transcriptLimit {
		t.lines = append([]string(nil), t.lines[len(t.lines)-transcriptLimit:]...)
	}
}

// View reflows copies; shrinking a window cannot discard the original text.
// offset is a count of physical rows back from the newest command output.
func (t *Transcript) View(width, rows, offset int) string {
	if rows <= 0 || len(t.lines) == 0 {
		return ""
	}
	if t.wrapped == nil || t.width != width {
		t.width = width
		t.wrapped = nil
		for _, line := range t.lines {
			t.wrapped = append(t.wrapped, strings.Split(ansi.Hardwrap(line, max(width, 1), true), "\n")...)
		}
	}
	end := max(min(rows, len(t.wrapped)), len(t.wrapped)-max(offset, 0))
	return strings.Join(t.wrapped[max(0, end-rows):end], "\n")
}

// Capture tees the actual stdout/stderr into a VT parser, preserving styles,
// carriage returns, spinner erasure and cursor movement. Fd still identifies
// the real terminal, so API commands keep their normal interactive behavior.
// The parser is bounded and lives only for the duration of one command.
func (t *Transcript) Capture(width int, stdout, stderr io.Writer, run func(io.Writer, io.Writer)) {
	width = max(width, 2)
	emulator := vt.NewEmulator(width, min(200, max(24, 32768/width)))
	defer emulator.Close()
	// Bound cells as well as rows: very wide terminals must not multiply
	// thousands of styled VT cells into an unbounded capture allocation.
	emulator.SetScrollbackSize(max(1, min(transcriptLimit, 131072/width)))
	drained := make(chan struct{})
	go func() { _, _ = io.Copy(io.Discard, emulator); close(drained) }()
	var mu sync.Mutex
	wrap := func(w io.Writer) io.Writer { return &transcriptWriter{Writer: w, emulator: emulator, mu: &mu} }
	run(wrap(stdout), wrap(stderr))
	var lines []string
	for _, line := range emulator.Scrollback().Lines() {
		lines = append(lines, line.Render())
	}
	visible := strings.Split(emulator.Render(), "\n")
	last := min(emulator.CursorPosition().Y, len(visible)-1)
	for last >= 0 && strings.TrimSpace(ansi.Strip(visible[last])) == "" {
		last--
	}
	lines = append(lines, visible[:last+1]...)
	if len(lines) > 0 {
		t.Append(strings.Join(lines, "\n"))
	}
	_ = emulator.Close()
	<-drained
}

type transcriptWriter struct {
	io.Writer
	emulator *vt.Emulator
	mu       *sync.Mutex
}

func (w *transcriptWriter) Fd() uintptr {
	if f, ok := w.Writer.(interface{ Fd() uintptr }); ok {
		return f.Fd()
	}
	return ^uintptr(0)
}
func (w *transcriptWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n, err := w.Writer.Write(p)
	// The OS terminal driver expands LF to CRLF; our tee sees pre-driver bytes.
	_, _ = w.emulator.WriteString(strings.ReplaceAll(string(p[:n]), "\n", "\r\n"))
	return n, err
}
