package prompt

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestControlContextDoesNotConsumeOrReplaceAnEditedPrompt(t *testing.T) {
	directory, err := os.MkdirTemp("/tmp", "vf-context-control-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(directory)
	c, err := OpenControl(filepath.Join(directory, "prompt.sock"))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	got := make(chan string, 1)
	c.SetContextHandler(func(value json.RawMessage) error { got <- string(value); return nil })
	// The context control works while a command is running, when prompt requests
	// are intentionally paused. It never asks the input model to redraw or quit.
	conn, err := net.Dial("unix", c.listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	json.NewEncoder(conn).Encode(map[string]any{"type": "context", "context": map[string]string{"workspaceID": "w"}})
	var reply map[string]string
	if err := json.NewDecoder(conn).Decode(&reply); err != nil {
		t.Fatal(err)
	}
	if reply["status"] != "accepted" || !strings.Contains(<-got, "workspaceID") {
		t.Fatal(reply)
	}
	if c.active {
		t.Fatal("context update activated the prompt")
	}
}

func controlCall(t *testing.T, c *Controller, command string) <-chan string {
	t.Helper()
	result := make(chan string, 1)
	go func() {
		conn, err := net.Dial("unix", c.listener.Addr().String())
		if err != nil {
			result <- err.Error()
			return
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(3 * time.Second))
		json.NewEncoder(conn).Encode(map[string]any{"command": command, "run": true})
		var reply map[string]string
		if err := json.NewDecoder(conn).Decode(&reply); err != nil {
			result <- err.Error()
			return
		}
		result <- reply["status"]
	}()
	return result
}
func TestControlPreservesDraftAndAcceptsOnlyAtNativePrompt(t *testing.T) {
	directory, err := os.MkdirTemp("/tmp", "vf-control-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(directory)
	c, err := OpenControl(filepath.Join(directory, "prompt.sock"))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if got := <-controlCall(t, c, "version"); got != "busy" {
		t.Fatal(got)
	}
	c.resume()
	m := testModel().typed("draft")
	adapter := &inlineModel{model: m, control: c}
	reply := controlCall(t, c, "version")
	msg := c.next()()
	adapter.Update(msg)
	if got := <-reply; got != "draft" || m.input.Value() != "draft" || m.done {
		t.Fatal("request replaced an edited draft", got)
	}
	m.setLine("")
	reply = controlCall(t, c, "version")
	msg = c.next()()
	adapter.Update(msg)
	if got := <-reply; got != "accepted" || !m.done || m.line != "version" {
		t.Fatal("native command was not submitted", got)
	}
	if got := <-controlCall(t, c, "version"); got != "busy" {
		t.Fatal("a running command was interrupted", got)
	}
	// A prior read's waiting command must not consume a later read's request.
	c.resume()
	old := c.next()
	c.pause()
	c.resume()
	done := make(chan struct{})
	go func() { old(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("old prompt waiter survived its read")
	}
	m = testModel()
	adapter = &inlineModel{model: m, control: c}
	reply = controlCall(t, c, "version")
	adapter.Update(c.next()())
	if got := <-reply; got != "accepted" {
		t.Fatal("second read lost request", got)
	}
}
