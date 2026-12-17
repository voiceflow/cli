package client

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

// NewClient has to build its client with newHTTPClient under the spinner and
// diagnostics wrappers, or a stored token follows a redirect off Voiceflow.
// credscope_test.go calls newHTTPClient directly, so only a request through
// NewClient catches a NewClient that stops using it.
//
// Every host resolves to two local servers, https on :443 and plain http on
// anything else, so the requests can name real Voiceflow hosts.
func TestNewClientKeepsStoredCredentialsWithVoiceflow(t *testing.T) {
	type hit struct{ url, auth string }
	var hits []hit
	var redirectTo string
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		}
		hits = append(hits, hit{scheme + "://" + r.Host + r.URL.Path, r.Header.Get("Authorization")})
		if r.Host == "api.voiceflow.com" && r.URL.Path != "/after" {
			http.Redirect(w, r, redirectTo, http.StatusTemporaryRedirect)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[]}`))
	})
	secure := httptest.NewTLSServer(handler)
	t.Cleanup(secure.Close)
	plain := httptest.NewServer(handler)
	t.Cleanup(plain.Close)

	transport := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = transport })
	http.DefaultTransport = &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			target := plain.Listener.Addr().String()
			if strings.HasSuffix(addr, ":443") {
				target = secure.Listener.Addr().String()
			}
			return (&net.Dialer{}).DialContext(ctx, network, target)
		},
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // a local test server
	}

	cases := []struct {
		name string
		to   string
		// wantAuth is the Authorization the redirect target gets; empty when
		// the redirect is refused before it is sent.
		wantAuth string
	}{
		{"same Voiceflow host", "https://api.voiceflow.com/after", "Bearer vfp_stored"},
		{"Voiceflow subdomain", "https://eu.api.voiceflow.com/after", "Bearer vfp_stored"},
		// Go itself keeps Authorization on a redirect to the same host over
		// plain http, so only the redirect policy stops this one.
		{"same host over plain http", "http://api.voiceflow.com/after", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			hits, redirectTo = nil, tc.to
			dir := credentialHome(t, fakeKeyring{})
			writeFile(t, filepath.Join(dir, "config.yaml"), "security:\n  token: vfp_stored\n")
			initConfig(t)

			sdkClient, err := NewClient(newCommand(t, "--server-url", "https://api.voiceflow.com"))
			if err != nil {
				t.Fatal(err)
			}
			_, err = sdkClient.Workspace.List(context.Background())

			if len(hits) == 0 || hits[0].auth != "Bearer vfp_stored" {
				t.Fatalf("hits = %v, want the first request to carry the stored token", hits)
			}
			if tc.wantAuth == "" {
				if err == nil || !strings.Contains(err.Error(), "refusing to follow a redirect") {
					t.Fatalf("err = %v, want the redirect refused", err)
				}
				if len(hits) > 1 {
					t.Errorf("the redirect was followed: %v", hits[1:])
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(hits) != 2 || hits[1].auth != tc.wantAuth {
				t.Errorf("hits = %v, want the redirect target to get %q", hits, tc.wantAuth)
			}
		})
	}
}
