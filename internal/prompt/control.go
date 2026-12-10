package prompt

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// Controller is a session-local integration. Only the native model may accept
// a request: a user's draft and a running command are never interrupted.
type Controller struct {
	mu             sync.Mutex
	active         bool
	requests       chan *controlRequest
	readDone       chan struct{}
	done           chan struct{}
	listener       net.Listener
	closeOnce      sync.Once
	contextHandler func(json.RawMessage) error
}
type controlRequest struct {
	Type    string          `json:"type,omitempty"`
	Context json.RawMessage `json:"context,omitempty"`
	Command string          `json:"command"`
	Run     bool            `json:"run"`
	reply   chan string
}

// Context updates are independent of prompt editing. They affect the next
// command, preserving an edited draft and any currently running request.
func (c *Controller) SetContextHandler(handler func(json.RawMessage) error) {
	c.mu.Lock()
	c.contextHandler = handler
	c.mu.Unlock()
}

func OpenControl(path string) (*Controller, error) {
	if path == "" {
		return nil, nil
	}
	if !filepath.IsAbs(path) {
		return nil, fmt.Errorf("VF_PROMPT_SOCKET must be an absolute path")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSocket != 0 {
		conn, err := net.DialTimeout("unix", path, 100*time.Millisecond)
		if err == nil {
			conn.Close()
			return nil, fmt.Errorf("another vf prompt owns the control socket")
		}
		if err = os.Remove(path); err != nil {
			return nil, err
		}
	}
	l, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	if err = os.Chmod(path, 0600); err != nil {
		l.Close()
		return nil, err
	}
	c := &Controller{listener: l, done: make(chan struct{})}
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go c.handle(conn)
		}
	}()
	return c, nil
}
func (c *Controller) Close() { c.closeOnce.Do(func() { c.pause(); close(c.done); c.listener.Close() }) }
func (c *Controller) resume() {
	c.mu.Lock()
	c.active = true
	c.requests = make(chan *controlRequest)
	c.readDone = make(chan struct{})
	c.mu.Unlock()
}
func (c *Controller) pause() {
	c.mu.Lock()
	if c.active {
		c.active = false
		close(c.readDone)
	}
	c.mu.Unlock()
}
func (c *Controller) next() tea.Cmd {
	c.mu.Lock()
	requests, done := c.requests, c.readDone
	c.mu.Unlock()
	return func() tea.Msg {
		select {
		case request := <-requests:
			return request
		case <-done:
			return nil
		case <-c.done:
			return nil
		}
	}
}
func (c *Controller) handle(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	var request controlRequest
	decode := json.NewDecoder(io.LimitReader(conn, 32768))
	decode.DisallowUnknownFields()
	if decode.Decode(&request) != nil {
		return
	}
	if request.Type == "context" && len(request.Context) > 0 && request.Command == "" && !request.Run {
		c.mu.Lock()
		handler := c.contextHandler
		c.mu.Unlock()
		status := "busy"
		if handler != nil && handler(request.Context) == nil {
			status = "accepted"
		}
		_ = json.NewEncoder(conn).Encode(map[string]string{"status": status})
		return
	}
	if request.Type != "" || len(request.Context) > 0 || request.Command == "" || len(request.Command) > 8000 || strings.ContainsAny(request.Command, "\r\n\x00\x1b") {
		return
	}
	request.reply = make(chan string, 1)
	status := "busy"
	c.mu.Lock()
	active, requests, done := c.active, c.requests, c.readDone
	c.mu.Unlock()
	if active {
		select {
		case requests <- &request:
			select {
			case status = <-request.reply:
			case <-c.done:
			case <-time.After(time.Second):
			}
		case <-done:
		case <-time.After(100 * time.Millisecond):
		case <-c.done:
		}
	}
	_ = json.NewEncoder(conn).Encode(map[string]string{"status": status})
}
