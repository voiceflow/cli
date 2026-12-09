package prompt

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

func TestTranscriptCapturesFinalVTStateAndRetainsTextAcrossResize(t *testing.T) {
	var out, stderr bytes.Buffer
	transcript := &Transcript{}
	transcript.Capture(80, &out, &stderr, func(w, e io.Writer) {
		io.WriteString(w, "\x1b[31mspinning\x1b[0m\r\x1b[2K\x1b[32mRESULT-1234567890\x1b[0m\n")
		io.WriteString(e, "error detail\n")
	})
	wide := transcript.View(80, 24, 0)
	if strings.Contains(wide, "spinning") || !strings.Contains(wide, "RESULT-1234567890") || !strings.Contains(wide, "error detail") || !strings.Contains(wide, "\x1b[") {
		t.Fatalf("wrong final output: %q", wide)
	}
	if !strings.Contains(transcript.View(5, 24, 0), "\n") {
		t.Fatal("narrow view must wrap")
	}
	if transcript.View(80, 24, 0) != wide {
		t.Fatal("narrow view discarded history")
	}
	transcript.Clear()
	if transcript.View(80, 24, 0) != "" {
		t.Fatal("clear retained output")
	}
}

func TestTranscriptHistoryIsBounded(t *testing.T) {
	transcript := &Transcript{}
	for i := 0; i < transcriptLimit+50; i++ {
		transcript.Append("row")
	}
	if len(transcript.lines) != transcriptLimit {
		t.Fatal("history is unbounded")
	}
}
