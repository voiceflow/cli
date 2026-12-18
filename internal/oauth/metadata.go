package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
)

// Metadata is the subset of RFC 8414 authorization server metadata the login
// flow needs.
type Metadata struct {
	Issuer                        string   `json:"issuer"`
	AuthorizationEndpoint         string   `json:"authorization_endpoint"`
	TokenEndpoint                 string   `json:"token_endpoint"`
	RegistrationEndpoint          string   `json:"registration_endpoint"`
	ScopesSupported               []string `json:"scopes_supported"`
	GrantTypesSupported           []string `json:"grant_types_supported"`
	ResponseTypesSupported        []string `json:"response_types_supported"`
	CodeChallengeMethodsSupported []string `json:"code_challenge_methods_supported"`
	// PromptValuesSupported lists the "prompt" values the authorization
	// endpoint accepts (OpenID Connect Prompt Create 1.0). Signup needs
	// "create" here.
	PromptValuesSupported []string `json:"prompt_values_supported"`
	// AuthorizationResultURI is the server's own page for how a login went
	// (not part of RFC 8414). Empty leaves the CLI to show its own.
	AuthorizationResultURI string `json:"authorization_result_uri,omitempty"`
}

// fallbackMetadata mirrors the published document at
// https://auth-api.voiceflow.com/.well-known/oauth-authorization-server and is
// used only when discovery fails, so a transient blip on the well-known route
// does not break login. It deliberately claims no prompt values: if discovery
// fails, signup falls back to an ordinary login rather than sending a
// parameter the server may reject.
var fallbackMetadata = Metadata{
	Issuer:                        DefaultIssuer,
	AuthorizationEndpoint:         DefaultIssuer + "/v1alpha1/oauth2/authorize",
	TokenEndpoint:                 DefaultIssuer + "/v1alpha1/oauth2/token",
	RegistrationEndpoint:          DefaultIssuer + "/v1alpha1/oauth2/register",
	ScopesSupported:               []string{"universal.workspace.read", "universal.workspace.write"},
	GrantTypesSupported:           []string{"authorization_code", "refresh_token"},
	ResponseTypesSupported:        []string{"code"},
	CodeChallengeMethodsSupported: []string{"S256"},
}

// metadataURL builds the well-known discovery URL for an issuer. Per RFC 8414
// the path component of the issuer is inserted after the well-known segment.
func metadataURL(issuer string) (string, error) {
	u, err := url.Parse(strings.TrimSuffix(issuer, "/"))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", fmt.Errorf("invalid issuer %q", issuer)
	}
	if err := requireSecure("issuer", issuer); err != nil {
		return "", err
	}
	path := strings.TrimSuffix(u.Path, "/")
	u.Path = "/.well-known/oauth-authorization-server" + path
	return u.String(), nil
}

// requireSecure rejects an OAuth URL that would carry codes or tokens in
// cleartext: it must be https, except on a loopback host for local
// development.
func requireSecure(what, raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return fmt.Errorf("invalid %s %q", what, raw)
	}
	switch u.Scheme {
	case "https":
		return nil
	case "http":
		if isLoopbackHost(u.Hostname()) {
			return nil
		}
	}
	return fmt.Errorf("%s %q must use https", what, raw)
}

// secureRedirects is an http.Client CheckRedirect policy that applies
// requireSecure to every hop, so an https endpoint cannot redirect a code,
// refresh token, or discovery request onto plain http. It keeps the default
// limit of 10 redirects.
func secureRedirects(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("stopped after 10 redirects")
	}
	return requireSecure("redirect target", req.URL.String())
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// discover fetches authorization server metadata for the issuer. It never
// fails: a discovery error falls back to the known endpoint layout, which is
// reported through the returned error for display but still yields usable
// metadata.
func discover(ctx context.Context, hc *http.Client, issuer string) (Metadata, error) {
	md, err := fetchMetadata(ctx, hc, issuer)
	if err != nil {
		fb := fallbackMetadata
		if issuer != DefaultIssuer {
			// Only the default issuer has a known endpoint layout.
			return Metadata{}, err
		}
		return fb, err
	}
	return md, nil
}

func fetchMetadata(ctx context.Context, hc *http.Client, issuer string) (Metadata, error) {
	endpoint, err := metadataURL(issuer)
	if err != nil {
		return Metadata{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return Metadata{}, fmt.Errorf("build discovery request: %w", err)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := hc.Do(req)
	if err != nil {
		return Metadata{}, fmt.Errorf("fetch %s: %w", endpoint, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return Metadata{}, fmt.Errorf("read %s: %w", endpoint, err)
	}
	if resp.StatusCode != http.StatusOK {
		return Metadata{}, fmt.Errorf("discovery at %s returned %s", endpoint, resp.Status)
	}

	var md Metadata
	if err := json.Unmarshal(body, &md); err != nil {
		return Metadata{}, fmt.Errorf("parse discovery document: %w", err)
	}
	if md.AuthorizationEndpoint == "" || md.TokenEndpoint == "" {
		return Metadata{}, fmt.Errorf("discovery document at %s is missing required endpoints", endpoint)
	}
	for _, ep := range []struct{ name, url string }{
		{"authorization endpoint", md.AuthorizationEndpoint},
		{"token endpoint", md.TokenEndpoint},
		{"registration endpoint", md.RegistrationEndpoint},
	} {
		if ep.url == "" {
			continue
		}
		if err := requireSecure(ep.name, ep.url); err != nil {
			return Metadata{}, fmt.Errorf("discovery document at %s: %w", endpoint, err)
		}
	}
	// RFC 8414 §3.3: the issuer in the document must be present and identical
	// to the one the request was built from. Accepting a missing or different
	// value would let one server's metadata be persisted as another's.
	want := strings.TrimSuffix(issuer, "/")
	if md.Issuer == "" {
		return Metadata{}, fmt.Errorf("discovery document at %s states no issuer", endpoint)
	}
	if strings.TrimSuffix(md.Issuer, "/") != want {
		return Metadata{}, fmt.Errorf("discovery document at %s is for issuer %q, not %q", endpoint, md.Issuer, want)
	}
	return md, nil
}

// supportsS256 reports whether the server advertises the S256 challenge
// method. An empty list is treated as supported: RFC 8414 makes the field
// optional and S256 is mandatory for public native clients.
func (m Metadata) supportsS256() bool {
	if len(m.CodeChallengeMethodsSupported) == 0 {
		return true
	}
	for _, method := range m.CodeChallengeMethodsSupported {
		if strings.EqualFold(method, "S256") {
			return true
		}
	}
	return false
}

// supportsPrompt reports whether the server advertises the given "prompt"
// value. Unlike supportsS256, an empty list means unsupported: the
// authorization endpoint rejects parameters it does not know.
func (m Metadata) supportsPrompt(value string) bool {
	for _, v := range m.PromptValuesSupported {
		if v == value {
			return true
		}
	}
	return false
}
