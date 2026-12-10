// Hosted Dev Bench telemetry. This observer never changes request/response bytes
// and is inert in the native CLI unless its private Unix socket is supplied.
package client

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/spf13/cobra"
)

const profileBodyLimit = 2 * 1024 * 1024

type profileEvent struct {
	Type      string         `json:"type"`
	ID        string         `json:"id"`
	Phase     string         `json:"phase"`
	At        float64        `json:"at"`
	StartedAt int64          `json:"startedAt,omitempty"`
	Method    string         `json:"method,omitempty"`
	Path      string         `json:"path,omitempty"`
	Operation string         `json:"operation,omitempty"`
	Status    int            `json:"status,omitempty"`
	Failed    bool           `json:"failed,omitempty"`
	Truncated bool           `json:"truncated,omitempty"`
	Trace     map[string]any `json:"trace,omitempty"`
	body      []byte
}

type profileClient struct {
	inner             HTTPClient
	socket, operation string
}

// WrapClientForProfiler is opt-in and uses a bounded, asynchronous side channel.
// Prompts, outputs, headers, tokens and arbitrary debug metadata are never sent.
func WrapClientForProfiler(cmd *cobra.Command, inner HTTPClient) HTTPClient {
	socket := os.Getenv("VF_PROFILE_SOCKET")
	if socket == "" || IsDryRun(cmd) {
		return inner
	}
	return &profileClient{inner: inner, socket: socket, operation: cmd.CommandPath()}
}

func profileText(v any) string {
	s, _ := v.(string)
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	if len(s) > 160 {
		s = s[:160]
	}
	return s
}

// A path template is sufficient to identify a request. Never expose user IDs,
// project IDs, custom query values or URL credentials in the profiler stream.
func profilePath(path string) string {
	parts := strings.Split(path, "/")
	previous := ""
	for i, part := range parts {
		if i > 0 && (len(part) > 20 || (i > 1 && (previous == "user" || previous == "conversation" && part != "script" && part != "user"))) {
			parts[i] = ":id"
		}
		previous = part
	}
	return strings.Join(parts, "/")
}

func (c *profileClient) Do(req *http.Request) (*http.Response, error) {
	started := time.Now()
	idBytes := make([]byte, 12)
	_, _ = rand.Read(idBytes)
	id := hex.EncodeToString(idBytes)
	events := make(chan profileEvent, 16)
	// The CLI's hosted process is long lived. Socket congestion can drop optional
	// telemetry, but cannot stall network reads, command output or keyboard input.
	go func() {
		conn, err := net.DialUnix("unixgram", nil, &net.UnixAddr{Name: c.socket, Net: "unixgram"})
		if err != nil {
			for range events {
			}
			return
		}
		defer conn.Close()
		send := func(event profileEvent) {
			data, err := json.Marshal(event)
			if err != nil || len(data) > 8192 {
				return
			}
			_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Millisecond))
			_, _ = conn.Write(data)
		}
		for event := range events {
			send(event)
			if event.body != nil {
				for _, trace := range profileTraces(event.body) {
					send(profileEvent{Type: "profile", ID: id, Phase: "trace", At: event.At, Trace: trace})
				}
			}
		}
	}()
	send := func(event profileEvent) {
		event.Type = "profile"
		event.ID = id
		event.At = float64(time.Since(started).Microseconds()) / 1000
		select {
		case events <- event:
		default:
		}
	}
	send(profileEvent{Phase: "start", StartedAt: started.UnixMilli(), Method: req.Method, Path: profilePath(req.URL.Path), Operation: profileText(c.operation)})
	response, err := c.inner.Do(req)
	if err != nil {
		send(profileEvent{Phase: "end", Failed: true})
		close(events)
		return response, err
	}
	send(profileEvent{Phase: "headers", Status: response.StatusCode})
	if response.Body == nil {
		send(profileEvent{Phase: "end", Status: response.StatusCode})
		close(events)
		return response, nil
	}
	response.Body = &profileBody{ReadCloser: response.Body, send: send, events: events, status: response.StatusCode}
	return response, nil
}

type profileBody struct {
	io.ReadCloser
	send      func(profileEvent)
	events    chan profileEvent
	status    int
	once      sync.Once
	first     bool
	truncated bool
	captured  bytes.Buffer
}

func (b *profileBody) finish(failed bool) {
	b.once.Do(func() {
		b.send(profileEvent{Phase: "end", Status: b.status, Failed: failed, Truncated: b.truncated, body: append([]byte{}, b.captured.Bytes()...)})
		close(b.events)
	})
}
func (b *profileBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if n > 0 {
		if !b.first {
			b.first = true
			b.send(profileEvent{Phase: "first-byte"})
		}
		remaining := profileBodyLimit - b.captured.Len()
		if n > remaining {
			b.truncated = true
		}
		if remaining > 0 {
			b.captured.Write(p[:min(n, remaining)])
		}
	}
	if err != nil {
		b.finish(err != io.EOF)
	}
	return n, err
}
func (b *profileBody) Close() error { err := b.ReadCloser.Close(); b.finish(true); return err }

func profileTraces(body []byte) []map[string]any {
	var data struct {
		Traces []map[string]any `json:"traces"`
	}
	var traces []map[string]any
	if json.Unmarshal(body, &data) == nil {
		traces = data.Traces
	}
	// Also accept the native streaming contract. Preserve event timing supplied
	// by the runtime; arrival at a completed JSON response is not a token clock.
	if traces == nil {
		for _, line := range bytes.Split(body, []byte("\n")) {
			if !bytes.HasPrefix(line, []byte("data:")) {
				continue
			}
			var trace map[string]any
			if json.Unmarshal(bytes.TrimSpace(line[5:]), &trace) == nil {
				if nested, ok := trace["trace"].(map[string]any); ok {
					trace = nested
				}
				traces = append(traces, trace)
			}
		}
	}
	out := make([]map[string]any, 0, min(len(traces), 512))
	for _, trace := range traces {
		if len(out) >= 512 {
			break
		}
		payload, _ := trace["payload"].(map[string]any)
		metadata, _ := payload["metadata"].(map[string]any)
		safe := map[string]any{"type": profileText(trace["type"])}
		if value, ok := trace["time"].(float64); ok {
			safe["time"] = value
		}
		for _, key := range []string{"turnID", "state", "messageID", "callID"} {
			value := trace[key]
			if value == nil {
				value = payload[key]
			}
			if text := profileText(value); text != "" {
				safe[key] = text
			}
		}
		meta := map[string]any{}
		for _, key := range []string{"eventType", "model", "vendor", "provider", "toolType", "toolName", "toolCallID", "errorCategory", "errorType"} {
			if text := profileText(metadata[key]); text != "" {
				meta[key] = text
			}
		}
		for _, key := range []string{"latency", "latencyMS", "durationMS", "timeToFirstResponseMS", "inputTokens", "outputTokens", "tokens"} {
			if value, ok := metadata[key].(float64); ok && value >= 0 {
				meta[key] = value
			}
		}
		if value, ok := metadata["success"].(bool); ok {
			meta["success"] = value
		}
		if len(meta) > 0 {
			safe["metadata"] = meta
		}
		if safe["type"] != "" {
			out = append(out, safe)
		}
	}
	return out
}
