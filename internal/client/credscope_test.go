package client

import (
	"context"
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
