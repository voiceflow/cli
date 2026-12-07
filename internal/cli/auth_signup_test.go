package cli

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/spf13/cobra"

	"github.com/voiceflow/cli/internal/config"
)

// signupCommand returns a command aimed at serverURL, with a stored OAuth
// session issued for resource, as 'vf auth signup' leaves one behind.
func signupCommand(t *testing.T, serverURL, resource string) *cobra.Command {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("VF_SERVER_URL", "")
	dir := filepath.Join(home, ".config", "vf")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	session := `{"version":1,"issuer":"https://auth-api.voiceflow.com","resource":"` + resource + `","access_token":"new-session-token"}`
	if err := os.WriteFile(filepath.Join(dir, "oauth.json"), []byte(session), 0o600); err != nil {
		t.Fatal(err)
	}
	config.Reset()
	if err := config.Init("vf", "VF"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(config.Reset)

	cmd := &cobra.Command{Use: "signup"}
	cmd.Flags().String("server-url", "", "")
	cmd.Flags().String("token", "", "")
	if err := cmd.Flags().Set("server-url", serverURL); err != nil {
		t.Fatal(err)
	}
	return cmd
}

// After signup, VF_TOKEN or --token may belong to a different account than
// the one just created, so the workspace lookup must use the new session's
// token instead of the usual credential precedence.
func TestListSignupWorkspacesUsesTheNewSessionToken(t *testing.T) {
	var mu sync.Mutex
	var gotAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		gotAuth = r.Header.Get("Authorization")
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"workspaces": []map[string]any{{
			"id": "ws-1", "name": "My Workspace", "image": nil, "organizationID": "org-1",
			"createdAt": "2026-11-23T00:00:00Z", "updatedAt": "2026-11-23T00:00:00Z",
		}}})
	}))
	t.Cleanup(server.Close)

	cmd := signupCommand(t, server.URL, server.URL)
	// A --token flag outranks every other credential for ordinary commands.
	if err := cmd.Flags().Set("token", "someone-elses-token"); err != nil {
		t.Fatal(err)
	}

	workspaces, err := listSignupWorkspaces(context.Background(), cmd, "new-session-token")
	if err != nil {
		t.Fatalf("listSignupWorkspaces: %v", err)
	}
	if len(workspaces) != 1 || workspaces[0].ID != "ws-1" || workspaces[0].Name != "My Workspace" {
		t.Errorf("workspaces = %+v, want the listed workspace", workspaces)
	}
	if gotAuth != "Bearer new-session-token" {
		t.Errorf("Authorization = %q, want the new session's token", gotAuth)
	}
}

// The new session's token is stored, so it goes only to Voiceflow or the API
// the session was issued for, never to an arbitrary --server-url.
func TestListSignupWorkspacesKeepsTheTokenFromOtherServers(t *testing.T) {
	var mu sync.Mutex
	contacted := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		contacted = true
		mu.Unlock()
	}))
	t.Cleanup(server.Close)

	cmd := signupCommand(t, server.URL, "https://realtime-api.voiceflow.com")
	_, err := listSignupWorkspaces(context.Background(), cmd, "new-session-token")
	if err == nil || !strings.Contains(err.Error(), "refusing to send stored credentials") {
		t.Fatalf("err = %v, want the stored credential refused", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if contacted {
		t.Error("the server was contacted")
	}
}
