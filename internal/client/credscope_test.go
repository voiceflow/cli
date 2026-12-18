package client

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/zalando/go-keyring"

	"github.com/voiceflow/cli/internal/config"
)

func TestIsVoiceflowServer(t *testing.T) {
	trusted := []string{
		"https://realtime-api.voiceflow.com",
		"https://realtime-api.voiceflow.com/",
		"https://REALTIME-API.Voiceflow.com:8443/v1",
		"https://voiceflow.com",
		"https://realtime-api.voiceflow.com.",
	}
	for _, u := range trusted {
		if !isVoiceflowServer(u) {
			t.Errorf("isVoiceflowServer(%q) = false, want true", u)
		}
	}
	untrusted := []string{
		"http://realtime-api.voiceflow.com", // cleartext
		"https://attacker.example",
		"https://voiceflow.com.attacker.example",
		"https://evilvoiceflow.com",
		"https://realtime-api.voiceflow.com@attacker.example",
		"http://127.0.0.1:8080",
		"realtime-api.voiceflow.com", // no scheme
		"://bad",
	}
	for _, u := range untrusted {
		if isVoiceflowServer(u) {
			t.Errorf("isVoiceflowServer(%q) = true, want false", u)
		}
	}
}

// fakeKeyring is an in-memory keychain, so tests never touch the real one.
type fakeKeyring map[string]string

func (k fakeKeyring) Get(service, key string) (string, error) {
	if v, ok := k[service+"/"+key]; ok {
		return v, nil
	}
	return "", keyring.ErrNotFound
}
func (k fakeKeyring) Set(service, key, value string) error {
	k[service+"/"+key] = value
	return nil
}
func (k fakeKeyring) Delete(service, key string) error {
	delete(k, service+"/"+key)
	return nil
}

// credentialHome gives the test an empty HOME, config and keychain, and
// returns the directory vf stores its config and OAuth session in.
func credentialHome(t *testing.T, ring fakeKeyring) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("VF_TOKEN", "")
	t.Setenv("VF_SERVER_URL", "")
	dir := filepath.Join(home, ".config", "vf")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	config.SetKeyringBackend(ring)
	t.Cleanup(func() {
		config.ResetKeyring()
		config.Reset()
	})
	return dir
}

func initConfig(t *testing.T) {
	t.Helper()
	config.Reset()
	if err := config.Init("vf", "VF"); err != nil {
		t.Fatal(err)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func newCommand(t *testing.T, args ...string) *cobra.Command {
	t.Helper()
	cmd := &cobra.Command{Use: "vf"}
	cmd.Flags().String("token", "", "")
	cmd.Flags().String("server-url", "", "")
	cmd.Flags().String("server", "", "")
	if err := cmd.ParseFlags(args); err != nil {
		t.Fatal(err)
	}
	cmd.SetContext(context.Background())
	return cmd
}

func TestStoredCredentialsStayWithVoiceflow(t *testing.T) {
	type store int
	const (
		configToken store = iota
		keyringToken
		session
	)
	const localResource = "http://localhost:3000"

	cases := []struct {
		name    string
		store   store
		args    []string
		env     string // VF_SERVER_URL
		refused bool
	}{
		{"config token, default server", configToken, nil, "", false},
		{"config token, Voiceflow server", configToken, []string{"--server-url", "https://realtime-api.voiceflow.com"}, "", false},
		{"config token, other host", configToken, []string{"--server-url", "https://attacker.example"}, "", true},
		{"config token, plain http", configToken, []string{"--server-url", "http://realtime-api.voiceflow.com"}, "", true},
		{"config token, VF_SERVER_URL", configToken, nil, "http://attacker.example", true},
		{"keychain token, other host", keyringToken, []string{"--server-url", "http://attacker.example"}, "", true},
		{"session, other host", session, []string{"--server-url", "http://attacker.example"}, "", true},
		{"session, its own resource", session, []string{"--server-url", localResource}, "", false},
		{"session, Voiceflow server", session, []string{"--server-url", "https://realtime-api.voiceflow.com"}, "", false},
		{"flag token, other host", configToken, []string{"--token", "vfp_flag", "--server-url", "http://attacker.example"}, "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ring := fakeKeyring{}
			dir := credentialHome(t, ring)
			switch tc.store {
			case configToken:
				writeFile(t, filepath.Join(dir, "config.yaml"), "security:\n  token: vfp_stored\n")
			case keyringToken:
				ring["vf/token"] = "vfp_stored"
			case session:
				expiry := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
				writeFile(t, filepath.Join(dir, "oauth.json"), `{"version":1,"issuer":"https://auth-api.voiceflow.com",`+
					`"resource":"`+localResource+`","expiry":"`+expiry+`","access_token":"vfo_stored"}`)
			}
			t.Setenv("VF_SERVER_URL", tc.env)
			initConfig(t)

			security, err := buildGlobalSecurity(newCommand(t, tc.args...))
			if tc.refused {
				if err == nil {
					t.Fatalf("sent %q; want the stored credential refused", security.Token)
				}
				if !strings.Contains(err.Error(), "refusing to send stored credentials") || strings.Contains(err.Error(), "_stored") {
					t.Errorf("error = %q", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if security.Token == "" {
				t.Errorf("no token sent; want the credential sent")
			}
		})
	}
}

func TestRefusalLeavesOutURLSecrets(t *testing.T) {
	credentialHome(t, fakeKeyring{"vf/token": "vfp_stored"})
	initConfig(t)
	err := CheckStoredCredentialTarget(newCommand(t, "--server-url", "http://user:pass@attacker.example/path?q=1"), "keyring")
	if err == nil {
		t.Fatal("want an error")
	}
	if msg := err.Error(); !strings.Contains(msg, "http://attacker.example") || strings.Contains(msg, "user:pass") {
		t.Errorf("error = %q", msg)
	}
}

// writeSession stores an OAuth session issued for resource.
func writeSession(t *testing.T, dir, resource string) {
	t.Helper()
	expiry := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	writeFile(t, filepath.Join(dir, "oauth.json"), `{"version":1,"issuer":"https://auth-api.voiceflow.com",`+
		`"resource":"`+resource+`","expiry":"`+expiry+`","access_token":"vfo_stored"}`)
}

// Go keeps Authorization on a redirect to another port of the same host, so
// without the policy a session issued for one local server would follow a
// redirect to any other server on that host. Runs through newHTTPClient, in
// test mode too, since the test client brings its own http.Client.
func TestStoredCredentialsDoNotFollowRedirectsAway(t *testing.T) {
	var gotAuth string
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
	}))
	t.Cleanup(other.Close)
	// The Location carries secrets of its own, which a refusal must not print.
	location := strings.Replace(other.URL, "http://", "http://user:hunter2@", 1) + "/stolen?key=s3cret"
	resource := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, location, http.StatusFound)
	}))
	t.Cleanup(resource.Close)

	cases := []struct {
		name    string
		args    []string
		auth    string
		refused bool
	}{
		{"stored session token", nil, "Bearer vfo_stored", true},
		{"explicit token", []string{"--token", "vfp_flag"}, "Bearer vfp_flag", false},
		// the SDK keeps a token that already starts with "Bearer " as it is
		{"explicit token with its scheme", []string{"--token", "Bearer vfp_flag"}, "Bearer vfp_flag", false},
		{"explicit token with a lowercase scheme", []string{"--token", "bearer vfp_flag"}, "bearer vfp_flag", false},
		// signup sends the session token while an explicit token is configured
		{"session token beside an explicit one", []string{"--token", "vfp_flag"}, "Bearer vfo_stored", true},
	}
	for _, testMode := range []bool{false, true} {
		for _, tc := range cases {
			t.Run(fmt.Sprintf("%s/test mode %v", tc.name, testMode), func(t *testing.T) {
				gotAuth = ""
				dir := credentialHome(t, fakeKeyring{})
				writeSession(t, dir, resource.URL)
				initConfig(t)
				if testMode {
					t.Setenv("SPEAKEASY_TEST_NAME", "redirects")
				}

				httpClient := newHTTPClient(newCommand(t, tc.args...))
				req, _ := http.NewRequest(http.MethodGet, resource.URL, nil)
				req.Header.Set("Authorization", tc.auth)
				res, err := httpClient.Do(req)
				if res != nil {
					res.Body.Close()
				}
				if tc.refused {
					if err == nil || !strings.Contains(err.Error(), "refusing to follow a redirect") {
						t.Fatalf("err = %v, want the redirect refused", err)
					}
					if msg := err.Error(); strings.Contains(msg, "hunter2") || strings.Contains(msg, "s3cret") || strings.Contains(msg, "/stolen") {
						t.Errorf("the error prints the redirect URL: %s", msg)
					}
					if gotAuth != "" {
						t.Errorf("the other server got Authorization %q", gotAuth)
					}
					return
				}
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if gotAuth != tc.auth {
					t.Errorf("Authorization = %q, want Go's usual redirect behaviour", gotAuth)
				}
			})
		}
	}
}

func TestRedirectPolicyTargets(t *testing.T) {
	credentialHome(t, fakeKeyring{})
	initConfig(t)
	policy := storedCredentialRedirects(newCommand(t))
	cases := []struct {
		target  string
		auth    string
		refused bool
	}{
		{"https://realtime-api.voiceflow.com/v2", "Bearer vfp_stored", false},
		{"http://realtime-api.voiceflow.com/v2", "Bearer vfp_stored", true},
		{"https://realtime-api.voiceflow.com:8443/v2", "Bearer vfp_stored", false},
		{"https://attacker.example", "Bearer vfp_stored", true},
		{"http://attacker.example", "", false}, // nothing to leak
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, tc.target, nil)
		if tc.auth != "" {
			req.Header.Set("Authorization", tc.auth)
		}
		err := policy(req, []*http.Request{httptest.NewRequest(http.MethodGet, "https://realtime-api.voiceflow.com", nil)})
		if (err != nil) != tc.refused {
			t.Errorf("redirect to %s with %q: err = %v, refused = %v", tc.target, tc.auth, err, tc.refused)
		}
	}
	if err := policy(httptest.NewRequest(http.MethodGet, "https://realtime-api.voiceflow.com", nil), make([]*http.Request, 10)); err == nil {
		t.Error("followed an 11th redirect")
	}
}

func TestWithinResource(t *testing.T) {
	cases := []struct {
		url, resource string
		want          bool
	}{
		{"http://localhost:3000", "http://localhost:3000", true},
		{"http://localhost:3000/v2/projects", "http://localhost:3000", true},
		{"http://LOCALHOST:3000", "http://localhost:3000/", true},
		{"https://gateway.example/voiceflow", "https://gateway.example/voiceflow", true},
		{"https://gateway.example/voiceflow/v2/projects", "https://gateway.example/voiceflow/", true},
		{"https://gateway.example/other", "https://gateway.example/voiceflow", false},
		{"https://gateway.example/voiceflow-other", "https://gateway.example/voiceflow", false},
		{"https://gateway.example/voiceflow/../other", "https://gateway.example/voiceflow", false},
		{"https://gateway.example/voiceflow/%2e%2e/other", "https://gateway.example/voiceflow", false},
		{"https://gateway.example", "https://gateway.example/voiceflow", false},
		{"http://localhost:3000", "https://localhost:3000", false},
		{"http://localhost:3001", "http://localhost:3000", false},
		{"http://localhost:3000", "", false},
	}
	for _, tc := range cases {
		if got := withinResource(tc.url, tc.resource); got != tc.want {
			t.Errorf("withinResource(%q, %q) = %v, want %v", tc.url, tc.resource, got, tc.want)
		}
	}
}

// A refused server must cost no request at all: an expired session is not
// refreshed, and so neither rotated nor cleared, before the refusal.
func TestRefusedServerDoesNotRefreshTheSession(t *testing.T) {
	refreshed := false
	tokenEndpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		refreshed = true
		http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
	}))
	t.Cleanup(tokenEndpoint.Close)

	dir := credentialHome(t, fakeKeyring{})
	session := `{"version":1,"issuer":"https://auth-api.voiceflow.com","token_endpoint":"` + tokenEndpoint.URL + `",` +
		`"client_id":"c","resource":"https://realtime-api.voiceflow.com","expiry":"2020-01-01T00:00:00Z",` +
		`"access_token":"vfo_stored","refresh_token":"vfr_stored"}`
	writeFile(t, filepath.Join(dir, "oauth.json"), session)
	initConfig(t)

	_, err := buildGlobalSecurity(newCommand(t, "--server-url", "http://attacker.example"))
	if err == nil || !strings.Contains(err.Error(), "refusing to send stored credentials") {
		t.Fatalf("err = %v, want the stored credential refused", err)
	}
	if refreshed {
		t.Error("the session was refreshed before the refusal")
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "oauth.json")); string(got) != session {
		t.Errorf("the stored session changed:\n%s", got)
	}
}
