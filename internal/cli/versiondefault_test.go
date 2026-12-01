package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/voiceflow/cli/internal/output"
)

// bodyServer answers a request whose path ends in one of routes with that
// route's answer, and records each as the route and the JSON body it carried.
func bodyServer(t *testing.T, routes map[string]string) (url string, seen func() []sentRequest) {
	t.Helper()
	var mu sync.Mutex
	var got []sentRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		body := map[string]json.RawMessage{}
		_ = json.Unmarshal(raw, &body)
		w.Header().Set("Content-Type", "application/json")
		for route, answer := range routes {
			if strings.HasSuffix(r.URL.Path, route) {
				mu.Lock()
				got = append(got, sentRequest{route: route, body: body})
				mu.Unlock()
				io.WriteString(w, answer)
				return
			}
		}
		t.Errorf("unexpected request %s %s", r.Method, r.URL)
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv.URL, func() []sentRequest {
		mu.Lock()
		defer mu.Unlock()
		return append([]sentRequest(nil), got...)
	}
}

type sentRequest struct {
	route string
	body  map[string]json.RawMessage
}

// runMode runs vf with args against url, in agent mode or not, and returns
// all it printed and the error.
func runMode(t *testing.T, url string, agent bool, args ...string) (string, error) {
	t.Helper()
	t.Setenv("VF_TOKEN", "vfp_fake")
	t.Setenv("VF_SERVER_URL", url)
	t.Setenv("HOME", t.TempDir())
	output.ResetAgentMode()
	t.Cleanup(output.ResetAgentMode)
	root, err := NewRootCommand()
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	root.SetOut(&buf)
	root.SetErr(&buf)
	root.SetIn(strings.NewReader(""))
	mode := "--agent-mode=false"
	if agent {
		mode = "--agent-mode"
	}
	root.SetArgs(append(args, mode, "--no-interactive"))
	_, err = root.ExecuteC()
	return buf.String(), err
}

// `conversation send` and `knowledge-base query` talk to the draft unless
// --version-param says published, as run-script does. Both required
// --version-param: left out, vf stopped to ask for it, or failed without a
// terminal. A send to the draft still compiles it first when it starts a
// conversation, and an unset --synthesis still sends nothing, so the API
// decides.
func TestSendAndQueryTalkToTheDraftByDefault(t *testing.T) {
	routes := map[string]string{"/compile": `{"message":"Environment compiled","durationMs":5}`, "/conversation/u1": freshTurn,
		"/knowledge-base/query": kbAnswer}
	cases := []struct {
		name     string
		args     []string
		requests string // the routes requested, in order
		version  string // the version the last request carried
	}{
		{"send", []string{"conversation", "send", "-u", "u1", "-p", "p1", "-e", "main", "-a", `{"type":"launch"}`}, "/compile /conversation/u1", `"draft"`},
		{"send --version-param published", []string{"conversation", "send", "-u", "u1", "-p", "p1", "-e", "main", "-a", `{"type":"launch"}`, "-v", "published"}, "/conversation/u1", `"published"`},
		{"query", []string{"knowledge-base", "query", "-p", "p1", "-e", "main", "--question", "When?"}, "/knowledge-base/query", `"draft"`},
		{"query --version-param published", []string{"knowledge-base", "query", "-p", "p1", "-e", "main", "--question", "When?", "-v", "published"}, "/knowledge-base/query", `"published"`},
	}
	for _, c := range cases {
		for _, agent := range []bool{false, true} {
			t.Run(c.name+map[bool]string{false: "", true: ", agent"}[agent], func(t *testing.T) {
				url, seen := bodyServer(t, routes)
				out, err := runMode(t, url, agent, c.args...)
				if err != nil {
					t.Fatalf("%v\n%s", err, out)
				}
				got := seen()
				var paths []string
				for _, r := range got {
					paths = append(paths, r.route)
				}
				if p := strings.Join(paths, " "); p != c.requests {
					t.Fatalf("requests = %q, want %q\n%s", p, c.requests, out)
				}
				last := got[len(got)-1].body
				if v := string(last["version"]); v != c.version {
					t.Errorf("version = %s, want %s", v, c.version)
				}
				if s, ok := last["synthesis"]; ok {
					t.Errorf("sent synthesis %s, which no flag asked for", s)
				}
			})
		}
	}

	t.Run("--synthesis=false is sent", func(t *testing.T) {
		url, seen := bodyServer(t, routes)
		out, err := runMode(t, url, false, "knowledge-base", "query", "-p", "p1", "-e", "main", "--question", "When?", "--synthesis=false")
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		if s := string(seen()[0].body["synthesis"]); s != "false" {
			t.Errorf("synthesis = %q, want false", s)
		}
	})
}

// Help says what draft and published are, that draft is the default, and
// that --synthesis is on unless turned off, and costs credits.
func TestVersionHelpSaysWhatEachVersionIs(t *testing.T) {
	cases := []struct {
		cmd  []string
		want []string
	}{
		{[]string{"conversation", "send"}, []string{`(default "draft")`, "draft, your latest edits", "published, what your live users talk to"}},
		{[]string{"knowledge-base", "query"}, []string{`(default "draft")`, "draft, as the draft agent sees it", "published, as your live agent sees it",
			"--synthesis", "It's on unless you pass --synthesis=false", "uses credits", "(default true)"}},
	}
	for _, c := range cases {
		t.Run(strings.Join(c.cmd, " "), func(t *testing.T) {
			out, err := runMode(t, "http://127.0.0.1:1", false, append(c.cmd, "--help")...)
			if err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			flat := strings.Join(strings.Fields(out), " ")
			for _, w := range c.want {
				if !strings.Contains(flat, w) {
					t.Errorf("help doesn't say %q:\n%s", w, out)
				}
			}
			for _, line := range strings.Split(out, "\n") {
				if strings.Contains(line, "--version-param") && strings.Contains(line, "[required]") {
					t.Errorf("--version-param is still required:\n%s", line)
				}
			}
		})
	}
}
