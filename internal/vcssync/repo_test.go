package vcssync

import (
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

func TestParseEnvFile(t *testing.T) {
	values := parseEnvFile("# comment\nexport VF_TOKEN=abc\nVFA_API_URL = \"https://x.voiceflow.com\" \nA='single # kept'\nB=plain # comment\nC=\"multi\nline\"\nD=\"esc\\nape\"\nE=\n")
	for key, want := range map[string]string{
		"VF_TOKEN":    "abc",
		"VFA_API_URL": "https://x.voiceflow.com",
		"A":           "single # kept",
		"B":           "plain",
		"C":           "multi\nline",
		"D":           "esc\nape",
		"E":           "",
	} {
		if got := values[key]; got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}

func TestLoadEnvFileKeepsVariablesAlreadySet(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("VF_TOKEN", "from-shell")
	t.Setenv("VFA_API_URL", "")
	os.Unsetenv("VFA_API_URL")
	writeTestFile(t, ".env.local", "VF_TOKEN=from-file\nVFA_API_URL=https://file.voiceflow.com\nOTHER=ignored\n")
	t.Setenv("OTHER", "")
	os.Unsetenv("OTHER")

	if err := LoadEnvFile(); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("VF_TOKEN"); got != "from-shell" {
		t.Errorf("VF_TOKEN = %q, want the shell's value", got)
	}
	if got := os.Getenv("VFA_API_URL"); got != "https://file.voiceflow.com" {
		t.Errorf("VFA_API_URL = %q, want the file's value", got)
	}
	if _, set := os.LookupEnv("OTHER"); set {
		t.Error("OTHER was set; only the variables vf sync reads are loaded")
	}
}

func TestReadRepoConfig(t *testing.T) {
	t.Chdir(t.TempDir())
	if config, err := ReadRepoConfig(); err != nil || config != (RepoConfig{}) {
		t.Fatalf("without voiceflow.yaml: %+v, %v", config, err)
	}
	writeTestFile(t, "voiceflow.yaml", "spec:\n  projectID: 65f1\n  api:\n    url: https://realtime-api.us-1.voiceflow.com\n")
	config, err := ReadRepoConfig()
	if err != nil {
		t.Fatal(err)
	}
	if config.ProjectID != "65f1" || config.APIURL != "https://realtime-api.us-1.voiceflow.com" {
		t.Fatalf("config = %+v", config)
	}
}

func TestBranchEnvironment(t *testing.T) {
	t.Setenv("VFA_DEFAULT_BRANCH", "trunk")
	for branch, want := range map[string]string{
		"trunk":              "main",
		"voiceflow/staging":  "staging",
		"voiceflow/":         "",
		"feature/new-prompt": "",
	} {
		t.Setenv("GITHUB_REF_NAME", branch)
		if got := BranchEnvironment(); got != want {
			t.Errorf("on %s: %q, want %q", branch, got, want)
		}
	}
}

func TestBranchEnvironmentReadsGit(t *testing.T) {
	repo := newGitRepo(t)
	t.Setenv("GITHUB_REF_NAME", "")
	t.Setenv("VFA_DEFAULT_BRANCH", "")
	git(t, repo, "checkout", "-q", "-b", "voiceflow/qa")
	git(t, repo, "commit", "-q", "--allow-empty", "-m", "init")
	t.Chdir(repo)
	if got := BranchEnvironment(); got != "qa" {
		t.Fatalf("BranchEnvironment = %q, want qa", got)
	}
	git(t, repo, "checkout", "-q", "--detach")
	if got := CurrentBranch(); got != "" {
		t.Fatalf("CurrentBranch when detached = %q, want empty", got)
	}
}

func TestEndpointEncodesLikeEncodeURIComponent(t *testing.T) {
	api := &API{BaseURL: "https://realtime-api.voiceflow.com/ignored/path?q=1"}
	endpoint, err := api.Endpoint(ImportRoute, "proj 1/x", "env:ü!")
	if err != nil {
		t.Fatal(err)
	}
	want := "https://realtime-api.voiceflow.com/v1alpha1/vcs/sync/import?projectID=proj%201%2Fx&environmentAlias=env%3A%C3%BC!"
	if endpoint.String() != want {
		t.Fatalf("endpoint = %s\nwant       %s", endpoint, want)
	}
	if _, err := (&API{BaseURL: "not a url"}).Endpoint(ExportRoute, "p", "e"); err == nil {
		t.Fatal("a base without a scheme and host was accepted")
	}
}

func TestOriginDropsDefaultPorts(t *testing.T) {
	for raw, want := range map[string]string{
		"https://Example.voiceflow.com:443/a": "https://example.voiceflow.com",
		"http://127.0.0.1:8080/a":             "http://127.0.0.1:8080",
		"http://[::1]:80/":                    "http://[::1]",
	} {
		u, _ := url.Parse(raw)
		if got := Origin(u); got != want {
			t.Errorf("Origin(%s) = %s, want %s", raw, got, want)
		}
	}
}

func TestReadImportResult(t *testing.T) {
	response, _ := ParseJSON([]byte(`{"environment":{"name":"Main","alias":"main"},"skipped":true}`))
	if got := ReadImportResult(response); got != (ImportResult{Skipped: true, EnvironmentName: "Main", EnvironmentAlias: "main"}) {
		t.Fatalf("result = %+v", got)
	}
	if got := ReadImportResult(NewMap()); got.EnvironmentName != "undefined" || got.Skipped {
		t.Fatalf("result without an environment = %+v", got)
	}
}

func TestBearerKeepsAnExistingPrefix(t *testing.T) {
	if bearer("VF.DM.abc") != "Bearer VF.DM.abc" || bearer("bearer x") != "bearer x" {
		t.Fatal("bearer prefixing differs from the SDK's")
	}
}

func TestWriteExportRefusesAPathOutsideTheDirectory(t *testing.T) {
	documents := []any{NewMap().Set("path", "../escape.yaml").Set("kind", "Test").Set("spec", NewMap())}
	out := t.TempDir()
	if err := WriteExport(documents, filepath.Join(out, "voiceflow")); err == nil {
		t.Fatal("wrote a document outside the export directory")
	}
	if _, err := os.Stat(filepath.Join(out, "escape.yaml")); err == nil {
		t.Fatal("escape.yaml was written")
	}
}
