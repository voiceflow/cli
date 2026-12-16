package update

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
)

// Source is where the latest version of a channel is read from.
type Source string

const (
	// SourceGitHub is the latest GitHub release, which the install scripts download.
	SourceGitHub Source = "github"
	// SourceNpm is the npm latest dist-tag. npm publishes after the GitHub
	// release and can lag it, so npm installs must not be offered a GitHub
	// version that npm cannot install yet.
	SourceNpm Source = "npm"
	// SourceGoProxy is the Go module proxy, which go install resolves through.
	SourceGoProxy Source = "go-proxy"
)

// SourceFor returns the source whose latest version method can install.
func SourceFor(method Method) Source {
	switch method {
	case MethodNpmGlobal, MethodNpmLocal, MethodNpx:
		return SourceNpm
	case MethodGo:
		return SourceGoProxy
	}
	return SourceGitHub
}

// Checker looks up the latest released version. The URLs are fields so tests
// can point them at a local server.
type Checker struct {
	Client     *http.Client
	GitHubURL  string
	NpmURL     string
	GoProxyURL string
}

// NewChecker returns a Checker for the public endpoints.
func NewChecker() *Checker {
	return &Checker{
		Client:     &http.Client{Timeout: 10 * time.Second},
		GitHubURL:  "https://github.com/voiceflow/cli/releases/latest",
		NpmURL:     "https://registry.npmjs.org/@voiceflow/cli/latest",
		GoProxyURL: "https://proxy.golang.org/github.com/voiceflow/cli/@latest",
	}
}

// Latest returns the latest release version in source, without a leading "v".
func (c *Checker) Latest(ctx context.Context, source Source) (string, error) {
	var (
		version string
		err     error
	)
	switch source {
	case SourceNpm:
		version, err = c.latestFromJSON(ctx, c.NpmURL, "the npm registry", func(body []byte) (string, error) {
			var manifest struct {
				Version string `json:"version"`
			}
			err := json.Unmarshal(body, &manifest)
			return manifest.Version, err
		})
	case SourceGoProxy:
		version, err = c.latestFromJSON(ctx, c.GoProxyURL, "the Go module proxy", func(body []byte) (string, error) {
			var info struct {
				Version string `json:"Version"`
			}
			err := json.Unmarshal(body, &info)
			return info.Version, err
		})
	default:
		version, err = c.latestFromGitHub(ctx)
	}
	if err != nil {
		return "", err
	}
	if !isRelease(version) {
		return "", fmt.Errorf("the latest version reported by %s, %q, is not a release version", source, version)
	}
	return strings.TrimPrefix(version, "v"), nil
}

// latestFromGitHub reads the tag that /releases/latest redirects to. Unlike
// api.github.com, the redirect has no 60-requests-an-hour limit for
// unauthenticated callers, and it already skips prereleases.
func (c *Checker) latestFromGitHub(ctx context.Context) (string, error) {
	client := *c.Client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.GitHubURL, nil)
	if err != nil {
		return "", err
	}
	response, err := client.Do(request)
	if err != nil {
		return "", fmt.Errorf("could not reach GitHub to look up the latest vf release (%w) — check network connectivity", err)
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 64<<10))

	if response.StatusCode < 300 || response.StatusCode >= 400 {
		return "", fmt.Errorf("GitHub returned HTTP %d for the latest vf release — this is usually transient", response.StatusCode)
	}
	location, err := response.Location()
	if err != nil {
		return "", fmt.Errorf("GitHub redirected the latest vf release to no location: %w", err)
	}
	tagPath, found := strings.CutPrefix(location.Path, "/voiceflow/cli/releases/tag/")
	if !found {
		return "", fmt.Errorf("GitHub redirected the latest vf release to an unexpected place: %s", location)
	}
	tag, err := url.PathUnescape(path.Base(tagPath))
	if err != nil {
		return "", fmt.Errorf("GitHub redirected the latest vf release to an unexpected place: %s", location)
	}
	return tag, nil
}

// latestFromJSON fetches a JSON document and extracts a version with parse.
func (c *Checker) latestFromJSON(ctx context.Context, endpoint, name string, parse func([]byte) (string, error)) (string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", err
	}
	request.Header.Set("Accept", "application/json")
	response, err := c.Client.Do(request)
	if err != nil {
		return "", fmt.Errorf("could not reach %s to look up the latest vf release (%w) — check network connectivity", name, err)
	}
	defer response.Body.Close()

	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return "", fmt.Errorf("could not read the response from %s: %w", name, err)
	}
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s returned HTTP %d for the latest vf release — this is usually transient", name, response.StatusCode)
	}
	version, err := parse(body)
	if err != nil {
		return "", fmt.Errorf("unexpected response from %s: %w", name, err)
	}
	return version, nil
}
