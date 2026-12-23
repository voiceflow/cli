package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/voiceflow/cli/internal/update"
)

// runVFUpdate runs vf update against install, with every version source served
// as latest, and returns what it printed.
func runVFUpdate(t *testing.T, install update.Install, goos, latest string, args ...string) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/releases/latest") {
			http.Redirect(w, r, "https://github.com/voiceflow/cli/releases/tag/v"+latest, http.StatusFound)
			return
		}
		_, _ = w.Write([]byte(`{"version":"` + latest + `","Version":"v` + latest + `"}`))
	}))
	t.Cleanup(server.Close)

	previousChecker, previousDetect := newUpdateChecker, detectInstall
	t.Cleanup(func() { newUpdateChecker, detectInstall = previousChecker, previousDetect })
	newUpdateChecker = func() *update.Checker {
		checker := update.NewChecker()
		checker.Client = server.Client()
		checker.GitHubURL = server.URL + "/voiceflow/cli/releases/latest"
		checker.NpmURL = server.URL + "/npm"
		checker.GoProxyURL = server.URL + "/goproxy"
		return checker
	}
	detectInstall = func() (update.Install, string) { return install, goos }

	root := &cobra.Command{Use: "vf"}
	root.PersistentFlags().String("output-format", "pretty", "")
	root.PersistentFlags().String("jq", "", "")
	initUpdateCmd(root)
	var stdout bytes.Buffer
	root.SetOut(&stdout)
	root.SetArgs(append([]string{"update"}, args...))
	if err := root.Execute(); err != nil {
		t.Fatalf("vf update: %v", err)
	}
	return stdout.String()
}

func TestUpdateCheckPrintsTheCommandForTheInstallChannel(t *testing.T) {
	got := runVFUpdate(t, update.Install{
		Method:         update.MethodNpmGlobal,
		PackageManager: update.PackageManagerPnpm,
		Version:        "0.360.0",
	}, "darwin", "0.368.0", "--check")

	for _, want := range []string{
		"vf 0.368.0 is available (you have 0.360.0).",
		"Installed with: pnpm, globally",
		"pnpm add -g @voiceflow/cli@0.368.0",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("output does not contain %q:\n%s", want, got)
		}
	}
}

func TestUpdateCheckSaysWhenUpToDate(t *testing.T) {
	got := runVFUpdate(t, update.Install{Method: update.MethodHomebrew, Formula: "vf", Version: "0.368.0"}, "darwin", "0.368.0", "--check")
	if !strings.Contains(got, "vf 0.368.0 is the latest version.") || strings.Contains(got, "Update with") {
		t.Fatalf("output:\n%s", got)
	}
}

func TestUpdateCheckWhenTheSourceLagsTheRunningVersion(t *testing.T) {
	got := runVFUpdate(t, update.Install{Method: update.MethodNpmGlobal, PackageManager: update.PackageManagerNpm, Version: "0.368.0"}, "linux", "0.331.0", "--check")
	if !strings.Contains(got, "vf 0.368.0 is up to date; the latest release on npm is 0.331.0.") || strings.Contains(got, "Update with") {
		t.Fatalf("output:\n%s", got)
	}
}

func TestUpdateCheckPrintsJSON(t *testing.T) {
	got := runVFUpdate(t, update.Install{
		Method:     update.MethodScript,
		Version:    "0.360.0",
		Executable: "/usr/local/bin/vf",
	}, "linux", "0.368.0", "--check", "--output-format", "json")

	var report update.Report
	if err := json.Unmarshal([]byte(got), &report); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, got)
	}
	if !report.UpdateAvailable || report.InstallMethod != update.MethodScript || report.LatestVersion != "0.368.0" ||
		!strings.Contains(report.Command, "VF_INSTALL_DIR=/usr/local/bin VF_VERSION=v0.368.0") {
		t.Fatalf("report = %+v", report)
	}
}

func TestUpdateCheckAppliesJq(t *testing.T) {
	got := runVFUpdate(t, update.Install{Method: update.MethodGo, Version: "0.368.0"}, "linux", "0.368.0", "--check", "--jq", ".updateAvailable")
	if strings.TrimSpace(got) != "false" {
		t.Fatalf("printed %q, want false", got)
	}
}

func TestUpdateUsagePrintsTheSchemaWithoutCheckingForUpdates(t *testing.T) {
	previousDetect := detectInstall
	t.Cleanup(func() { detectInstall = previousDetect })
	detectInstall = func() (update.Install, string) {
		t.Fatal("vf update --usage ran an update check")
		return update.Install{}, ""
	}

	root := &cobra.Command{Use: "vf"}
	root.PersistentFlags().Bool("usage", false, "")
	initUpdateCmd(root)
	var stdout bytes.Buffer
	root.SetOut(&stdout)
	root.SetArgs([]string{"update", "--usage"})
	if err := root.Execute(); err != nil {
		t.Fatalf("vf update --usage: %v", err)
	}
	if got := stdout.String(); !strings.HasPrefix(got, `cmd "update"`) || !strings.Contains(got, `flag "--check"`) {
		t.Fatalf("printed:\n%s", got)
	}
}

// A failed lookup with -o json is reported in the JSON error shape every vf
// command uses (errors.go), on stderr, with a non-zero exit, so a script
// sees the failure rather than a report it would mistake for an answer.
func TestUpdateCheckReportsALookupFailureAsJSON(t *testing.T) {
	previousChecker, previousDetect := newUpdateChecker, detectInstall
	t.Cleanup(func() { newUpdateChecker, detectInstall = previousChecker, previousDetect })
	newUpdateChecker = func() *update.Checker {
		checker := update.NewChecker()
		checker.GitHubURL = "http://127.0.0.1:1/unreachable"
		return checker
	}
	detectInstall = func() (update.Install, string) {
		return update.Install{Method: update.MethodScript, Version: "0.360.0", Executable: "/usr/local/bin/vf"}, "linux"
	}
	t.Setenv("HOME", t.TempDir())
	root, err := NewRootCommand()
	if err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	if err := execute(root, []string{"update", "--check", "-o", "json", "--agent-mode=false"}); err == nil {
		t.Fatal("vf update --check succeeded with no version source")
	}
	var envelope map[string]any
	if err := json.Unmarshal(stderr.Bytes(), &envelope); err != nil || envelope["error"] == nil {
		t.Fatalf("stderr is not a JSON error (%v): %q", err, stderr.String())
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want nothing", stdout.String())
	}
}
