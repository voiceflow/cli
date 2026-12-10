package client

import (
	"encoding/json"
	"github.com/spf13/cobra"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestHostedProfilerPreservesHTTPAndOnlySendsTimingMetadata(t *testing.T) {
	directory, _ := os.MkdirTemp("/tmp", "vf-profile-")
	defer os.RemoveAll(directory)
	socket := filepath.Join(directory, "profile.sock")
	conn, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: socket, Net: "unixgram"})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	t.Setenv("VF_PROFILE_SOCKET", socket)
	body := `{"traces":[{"type":"debug","time":1700000000100,"turnID":"turn-a","payload":{"metadata":{"eventType":"ai-result","model":"fixture-model","vendor":"fixture-provider","latency":80,"inputTokens":3,"outputTokens":4,"system":"never-send-prompt","output":"never-send-output","authorization":"never-send-token"}}}]}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer original-token" {
			t.Error("request authentication changed")
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, body)
	}))
	defer server.Close()
	cmd := &cobra.Command{Use: "vf"}
	cmd.Flags().Bool("dry-run", false, "")
	client := WrapClientForProfiler(cmd, server.Client())
	req, _ := http.NewRequest("POST", server.URL+"/v1/conversation/user/private-user?token=never-send-query", strings.NewReader("input"))
	req.Header.Set("Authorization", "Bearer original-token")
	response, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if string(got) != body {
		t.Fatal("response body changed")
	}
	seen := map[string]bool{}
	buffer := make([]byte, 8192)
	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	for !seen["trace"] {
		n, _, err := conn.ReadFromUnix(buffer)
		if err != nil {
			t.Fatal(err)
		}
		text := string(buffer[:n])
		for _, secret := range []string{"private-user", "never-send", "original-token", "system", "authorization"} {
			if strings.Contains(text, secret) {
				t.Fatalf("profiler exposed %q", secret)
			}
		}
		var event profileEvent
		if err = json.Unmarshal(buffer[:n], &event); err != nil {
			t.Fatal(err)
		}
		seen[event.Phase] = true
		if event.Phase == "trace" && event.Trace["metadata"].(map[string]any)["latency"] != float64(80) {
			t.Fatal("runtime timing lost")
		}
	}
	for _, phase := range []string{"start", "headers", "first-byte", "end", "trace"} {
		if !seen[phase] {
			t.Errorf("missing %s", phase)
		}
	}
}
func TestProfilerIsInertWithoutHostedSocket(t *testing.T) {
	t.Setenv("VF_PROFILE_SOCKET", "")
	cmd := &cobra.Command{}
	inner := &http.Client{}
	if WrapClientForProfiler(cmd, inner) != inner {
		t.Fatal("native default changed")
	}
}
func TestProfilerFailureCannotBreakHTTP(t *testing.T) {
	t.Setenv("VF_PROFILE_SOCKET", "/does-not-exist/profile.sock")
	cmd := &cobra.Command{}
	cmd.Flags().Bool("dry-run", false, "")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "unchanged") }))
	defer server.Close()
	req, _ := http.NewRequest("GET", server.URL, nil)
	res, err := WrapClientForProfiler(cmd, server.Client()).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if string(body) != "unchanged" {
		t.Fatal("telemetry failure modified result")
	}
}

func TestProfilerTemplatesStableConversationPaths(t *testing.T) {
	for _, path := range []string{"/v1/stable/conversation/private-user", "/v1/conversation/user/private-user"} {
		if strings.Contains(profilePath(path), "private-user") {
			t.Fatal("conversation identity leaked")
		}
	}
	if profilePath("/v1/stable/conversation/script") != "/v1/stable/conversation/script" {
		t.Fatal("operation name lost")
	}
}
