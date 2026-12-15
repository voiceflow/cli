package cli

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/voiceflow/cli/internal/config"
	"github.com/zalando/go-keyring"
)

// syncKeyring is a keychain in memory.
type syncKeyring map[string]string

func (k syncKeyring) Get(service, key string) (string, error) {
	if v, ok := k[service+"/"+key]; ok {
		return v, nil
	}
	return "", keyring.ErrNotFound
}
func (k syncKeyring) Set(service, key, value string) error { k[service+"/"+key] = value; return nil }
func (k syncKeyring) Delete(service, key string) error {
	delete(k, service+"/"+key)
	return nil
}

// syncSandbox gives the test an empty HOME, keychain and environment, and a
// Git repository as the working directory.
func syncSandbox(t *testing.T, ring syncKeyring) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	for _, key := range []string{"VF_TOKEN", "VF_SERVER_URL", "VF_TIMEOUT", "VFA_API_URL", "GITHUB_REF_NAME", "VFA_DEFAULT_BRANCH"} {
		t.Setenv(key, "")
		os.Unsetenv(key)
	}
	config.SetKeyringBackend(ring)
	t.Cleanup(func() {
		config.ResetKeyring()
		config.Reset()
	})
	repo := t.TempDir()
	t.Chdir(repo)
	runSyncGit(t, "init", "-q", ".")
	return repo
}

func runSyncGit(t *testing.T, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=vf", "-c", "user.email=vf@example.com", "-c", "commit.gpgsign=false"}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

// runVF runs vf in process and returns its output and exit status.
func runVF(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	root, err := NewRootCommand()
	if err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.SetArgs(args)
	if err := root.Execute(); err != nil {
		errOut.WriteString(err.Error())
		return out.String(), errOut.String(), ExitCode(err)
	}
	return out.String(), errOut.String(), 0
}

// recordedRequest is what the fake sync server received.
type recordedRequest struct {
	method, uri, authorization, body string
}

func syncServer(t *testing.T, status int, body string, delay time.Duration) (*httptest.Server, *[]recordedRequest) {
	t.Helper()
	var requests []recordedRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		requests = append(requests, recordedRequest{r.Method, r.URL.RequestURI(), r.Header.Get("Authorization"), string(data)})
		time.Sleep(delay)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return server, &requests
}

func TestSyncExportWritesTheExport(t *testing.T) {
	// Read before the sandbox changes the working directory.
	response, err := os.ReadFile(filepath.Join("..", "vcssync", "testdata", "export", "response.json"))
	if err != nil {
		t.Fatal(err)
	}
	syncSandbox(t, syncKeyring{})
	server, requests := syncServer(t, http.StatusOK, string(response), 0)
	t.Setenv("VF_TOKEN", "VF.DM.key")
	t.Setenv("GITHUB_REF_NAME", "voiceflow/staging")

	stdout, stderr, code := runVF(t, "sync", "export", "--project-id", "proj", "--server-url", server.URL)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	wd, _ := os.Getwd()
	if want := "Exported 9 VFA documents to " + filepath.Join(wd, "voiceflow") + "\n"; stdout != want {
		t.Fatalf("stdout = %q, want %q", stdout, want)
	}
	if got := (*requests)[0]; got.method != http.MethodGet ||
		got.uri != "/v1alpha1/vcs/sync/export?projectID=proj&environmentAlias=staging" ||
		got.authorization != "Bearer VF.DM.key" {
		t.Fatalf("request = %+v", got)
	}
	if _, err := os.Stat(filepath.Join("voiceflow", "functions", "lookup_patient", "code.js")); err != nil {
		t.Fatalf("code.js was not written: %v", err)
	}
}

func TestSyncExportFailsOnAnErrorResponse(t *testing.T) {
	syncSandbox(t, syncKeyring{})
	server, _ := syncServer(t, http.StatusForbidden, `{"message":"forbidden"}`, 0)
	_, stderr, code := runVF(t, "sync", "export", "--project-id", "proj", "--server-url", server.URL, "--token", "k")
	if code != 1 || !strings.Contains(stderr, `VFA export failed (403): {"message":"forbidden"}`) {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if _, err := os.Stat("voiceflow"); err == nil {
		t.Fatal("a failed export created the directory")
	}
}

func TestSyncExportWithDryRunWritesNothing(t *testing.T) {
	syncSandbox(t, syncKeyring{})
	server, requests := syncServer(t, http.StatusOK, `{"documents":[]}`, 0)
	_, stderr, code := runVF(t, "sync", "export", "--project-id", "proj", "--server-url", server.URL, "--token", "k", "--dry-run")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if len(*requests) != 0 {
		t.Fatalf("--dry-run sent %d requests", len(*requests))
	}
	if _, err := os.Stat("voiceflow"); err == nil {
		t.Fatal("--dry-run created the directory")
	}
}

func TestSyncApplyImportsAndReports(t *testing.T) {
	syncSandbox(t, syncKeyring{})
	writeSyncFile(t, "voiceflow/variables.yaml", "version: vfa/v1\nkind: VariableList\nmetadata: {key: variables}\nspec: {email: {color: blue}}\n")
	writeSyncFile(t, "voiceflow.yaml", "spec:\n  projectID: from-config\n")
	syncHeartbeat = 20 * time.Millisecond
	t.Cleanup(func() { syncHeartbeat = 10 * time.Second })
	server, requests := syncServer(t, http.StatusOK,
		`{"documents":[],"lock":{},"environment":{"name":"Main","alias":"main"},"skipped":false}`, 70*time.Millisecond)
	t.Setenv("VFA_API_URL", server.URL)
	t.Setenv("VF_TOKEN", "VF.DM.key")
	t.Setenv("GITHUB_REF_NAME", "trunk")
	t.Setenv("VFA_DEFAULT_BRANCH", "trunk")

	stdout, stderr, code := runVF(t, "sync", "apply", "--name", "VFA apply trunk abc1234", "--commit", "abc1234")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	for _, line := range []string{
		"Reading documents from ./voiceflow...\n",
		"Read 1 documents: 1 VariableList.\n",
		"Importing into project from-config, environment main, via " + server.URL + "\n",
		"Working environment: VFA apply trunk abc1234\n",
		"Still waiting for the import... (0s)\n",
		"Import responded 200 after 0s.\n",
		"Applied 1 documents to Main (main).\n",
	} {
		if !strings.Contains(stdout, line) {
			t.Errorf("stdout lacks %q:\n%s", line, stdout)
		}
	}
	want := `{"environment":{"name":"VFA apply trunk abc1234"},"documents":[{"version":"vfa/v1","kind":"VariableList","metadata":{"key":"variables"},"spec":{"email":{"color":"blue"}}}],"commit":"abc1234"}`
	if got := (*requests)[0]; got.method != http.MethodPost ||
		got.uri != "/v1alpha1/vcs/sync/import?projectID=from-config&environmentAlias=main" || got.body != want {
		t.Fatalf("request = %+v", got)
	}
}

func TestSyncApplyReportsASkippedCommit(t *testing.T) {
	syncSandbox(t, syncKeyring{})
	writeSyncFile(t, "voiceflow/.keep", "")
	server, _ := syncServer(t, http.StatusOK, `{"environment":{"name":"Staging","alias":"staging"},"skipped":true}`, 0)
	stdout, stderr, code := runVF(t, "sync", "apply", "--project-id", "p", "--environment-alias", "staging",
		"--name", "n", "--server-url", server.URL, "--token", "k")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if !strings.HasSuffix(stdout, "Staging (staging) already holds this commit, pushed from Voiceflow or applied before. Nothing to apply.\n") {
		t.Fatalf("stdout = %s", stdout)
	}
}

func TestSyncApplyOnABranchThatSyncsNothing(t *testing.T) {
	syncSandbox(t, syncKeyring{})
	server, requests := syncServer(t, http.StatusOK, `{}`, 0)
	t.Setenv("GITHUB_REF_NAME", "feature/x")
	t.Setenv("VFA_DEFAULT_BRANCH", "main")
	stdout, _, code := runVF(t, "sync", "apply", "--project-id", "p", "--name", "n", "--server-url", server.URL, "--token", "k")
	if code != 0 || stdout != "Branch feature/x syncs no environment. Nothing to apply.\n" || len(*requests) != 0 {
		t.Fatalf("exit %d, stdout %q, %d requests", code, stdout, len(*requests))
	}
}

func TestSyncUsageErrorsExitWithTwo(t *testing.T) {
	for name, args := range map[string][]string{
		"apply without --name":       {"sync", "apply", "--project-id", "p", "--token", "k"},
		"apply without a project":    {"sync", "apply", "--name", "n", "--token", "k"},
		"apply without a token":      {"sync", "apply", "--project-id", "p", "--name", "n"},
		"apply with an argument":     {"sync", "apply", "voiceflow"},
		"export without a project":   {"sync", "export", "--token", "k"},
		"export with an empty --out": {"sync", "export", "--out", ""},
		"apply with an empty --in":   {"sync", "apply", "--in", "", "--dry-run"},
	} {
		t.Run(name, func(t *testing.T) {
			syncSandbox(t, syncKeyring{})
			_, stderr, code := runVF(t, args...)
			if code != 2 || !strings.Contains(stderr, "--help' for usage") {
				t.Fatalf("exit %d, stderr %q", code, stderr)
			}
		})
	}
}

func TestSyncRefusesToSendAStoredTokenElsewhere(t *testing.T) {
	syncSandbox(t, syncKeyring{"vf/token": "stored-secret"})
	server, requests := syncServer(t, http.StatusOK, `{"documents":[]}`, 0)
	_, stderr, code := runVF(t, "sync", "export", "--project-id", "p", "--server-url", server.URL)
	if code != 1 || !strings.Contains(stderr, "refusing to send stored credentials") || len(*requests) != 0 {
		t.Fatalf("exit %d, stderr %q, %d requests", code, stderr, len(*requests))
	}
}

func TestSyncApplyWithDryRunPrintsTheRequestBody(t *testing.T) {
	syncSandbox(t, syncKeyring{})
	writeSyncFile(t, "voiceflow/variables.yaml", "version: vfa/v1\nkind: VariableList\nmetadata: {key: variables}\nspec: {email: {color: blue, x-note: skip}}\n")
	server, requests := syncServer(t, http.StatusOK, `{}`, 0)
	// No project, token or synced branch: a dry run needs none of them.
	stdout, stderr, code := runVF(t, "sync", "apply", "--dry-run", "--name", "Preview", "--commit", "abc1234", "--server-url", server.URL)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	want := "{\n  \"environment\": {\n    \"name\": \"Preview\"\n  },\n  \"documents\": [\n    {\n      \"version\": \"vfa/v1\",\n      \"kind\": \"VariableList\",\n      \"metadata\": {\n        \"key\": \"variables\"\n      },\n      \"spec\": {\n        \"email\": {\n          \"color\": \"blue\"\n        }\n      }\n    }\n  ],\n  \"commit\": \"abc1234\"\n}\n"
	if stdout != want {
		t.Fatalf("stdout = %s", stdout)
	}
	if len(*requests) != 0 {
		t.Fatalf("--dry-run sent %d requests", len(*requests))
	}
}

func TestSyncApplyWithDryRunWithoutANamePrintsTheDocuments(t *testing.T) {
	syncSandbox(t, syncKeyring{})
	writeSyncFile(t, "in/variables.yaml", "version: vfa/v1\nkind: VariableList\nmetadata: {key: variables}\nspec: {email: {color: blue}}\n")
	stdout, stderr, code := runVF(t, "sync", "apply", "--dry-run", "--in", "in")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if !strings.HasPrefix(stdout, "{\n  \"documents\": [\n") {
		t.Fatalf("stdout = %s", stdout)
	}
}

func TestSyncApplyWithDryRunFailsOnAnInvalidDocument(t *testing.T) {
	syncSandbox(t, syncKeyring{})
	writeSyncFile(t, "voiceflow/variables.yaml", "version: vfa/v1\nkind: VariableList\nmetadata: {key: variables}\nspec: {email: {colour: blue}}\n")
	stdout, stderr, code := runVF(t, "sync", "apply", "--dry-run")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "variable email: unknown field colour") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func writeSyncFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
