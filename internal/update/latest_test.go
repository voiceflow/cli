package update

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// testChecker returns a Checker whose endpoints are all served by handler.
func testChecker(t *testing.T, handler http.HandlerFunc) *Checker {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	checker := NewChecker()
	checker.Client = server.Client()
	checker.GitHubURL = server.URL + "/voiceflow/cli/releases/latest"
	checker.NpmURL = server.URL + "/npm/@voiceflow/cli/latest"
	checker.GoProxyURL = server.URL + "/goproxy/github.com/voiceflow/cli/@latest"
	return checker
}

// releaseServer serves each source's latest version the way the real
// endpoints do.
func releaseServer(github, npm, goProxy string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/releases/latest"):
			http.Redirect(w, r, "https://github.com/voiceflow/cli/releases/tag/"+github, http.StatusFound)
		case strings.HasPrefix(r.URL.Path, "/npm/"):
			_, _ = w.Write([]byte(`{"name":"@voiceflow/cli","version":"` + npm + `"}`))
		case strings.HasPrefix(r.URL.Path, "/goproxy/"):
			_, _ = w.Write([]byte(`{"Version":"` + goProxy + `","Time":"2026-12-14T22:25:41Z"}`))
		default:
			http.NotFound(w, r)
		}
	}
}

func TestLatestReadsEachSource(t *testing.T) {
	checker := testChecker(t, releaseServer("v0.368.0", "0.331.0", "v0.367.0"))
	for source, want := range map[Source]string{
		SourceGitHub:  "0.368.0",
		SourceNpm:     "0.331.0",
		SourceGoProxy: "0.367.0",
	} {
		got, err := checker.Latest(context.Background(), source)
		if err != nil {
			t.Fatalf("Latest(%s): %v", source, err)
		}
		if got != want {
			t.Errorf("Latest(%s) = %q, want %q", source, got, want)
		}
	}
}

func TestLatestRejectsBadResponses(t *testing.T) {
	for name, handler := range map[string]http.HandlerFunc{
		"GitHub answers without a redirect": func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("<html>"))
		},
		"GitHub redirects somewhere else": func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "https://github.com/login", http.StatusFound)
		},
		"GitHub redirects to a prerelease": releaseServer("v0.369.0-rc.1", "", ""),
		"GitHub is down": func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
		},
	} {
		t.Run(name, func(t *testing.T) {
			if got, err := testChecker(t, handler).Latest(context.Background(), SourceGitHub); err == nil {
				t.Fatalf("Latest returned %q, want an error", got)
			}
		})
	}

	for name, handler := range map[string]http.HandlerFunc{
		"npm returns an error": func(w http.ResponseWriter, r *http.Request) {
			http.NotFound(w, r)
		},
		"npm returns malformed JSON": func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("{"))
		},
		"npm returns no version": func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{}`))
		},
	} {
		t.Run(name, func(t *testing.T) {
			if got, err := testChecker(t, handler).Latest(context.Background(), SourceNpm); err == nil {
				t.Fatalf("Latest returned %q, want an error", got)
			}
		})
	}
}

func TestSourceFor(t *testing.T) {
	for method, want := range map[Method]Source{
		MethodScript:    SourceGitHub,
		MethodUnknown:   SourceGitHub,
		MethodHomebrew:  SourceGitHub,
		MethodNpmGlobal: SourceNpm,
		MethodNpmLocal:  SourceNpm,
		MethodNpx:       SourceNpm,
		MethodGo:        SourceGoProxy,
	} {
		if got := SourceFor(method); got != want {
			t.Errorf("SourceFor(%s) = %s, want %s", method, got, want)
		}
	}
}
