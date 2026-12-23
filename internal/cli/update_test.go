package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/voiceflow/cli/internal/update"
)

// fakeInstaller records the install vf update asks for, and fails with err.
type fakeInstaller struct {
	executable, version string
	calls               int
	err                 error
}

func (f *fakeInstaller) Install(_ context.Context, executable, version string) error {
	f.calls++
	f.executable, f.version = executable, version
	return f.err
}

// runVFUpdate runs vf update against install, with every version source served
// as latest, and returns what it printed. It fails the test if vf update
// errors or tries to replace the binary.
func runVFUpdate(t *testing.T, install update.Install, goos, latest string, args ...string) string {
	t.Helper()
	installer := &fakeInstaller{}
	out, err := runUpdateWith(t, installer, install, goos, latest, args...)
	if err != nil {
		t.Fatalf("vf update: %v", err)
	}
	if installer.calls != 0 {
		t.Fatalf("vf update replaced the binary with %s", installer.version)
	}
	return out
}

// runUpdateWith is runVFUpdate with installer standing in for the self-update,
// returning vf update's error instead of failing on it.
func runUpdateWith(t *testing.T, installer *fakeInstaller, install update.Install, goos, latest string, args ...string) (string, error) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/releases/latest") {
			http.Redirect(w, r, "https://github.com/voiceflow/cli/releases/tag/v"+latest, http.StatusFound)
			return
		}
		_, _ = w.Write([]byte(`{"version":"` + latest + `","Version":"v` + latest + `"}`))
	}))
	t.Cleanup(server.Close)

	previousChecker, previousDetect, previousInstaller := newUpdateChecker, detectInstall, newInstaller
	t.Cleanup(func() {
		newUpdateChecker, detectInstall, newInstaller = previousChecker, previousDetect, previousInstaller
	})
	newInstaller = func() binaryInstaller { return installer }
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
	root.PersistentFlags().Bool("dry-run", false, "")
	initUpdateCmd(root)
	var stdout bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(&bytes.Buffer{})
	root.SetArgs(append([]string{"update"}, args...))
	err := root.Execute()
	return stdout.String(), err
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
		report.Command != "/usr/local/bin/vf update --version 0.368.0" {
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

// scriptInstall is a script install of 0.360.0 in a temporary directory.
func scriptInstall(t *testing.T) update.Install {
	return update.Install{Method: update.MethodScript, Version: "0.360.0", Executable: t.TempDir() + "/vf"}
}

func TestUpdateReplacesAScriptInstall(t *testing.T) {
	installer := &fakeInstaller{}
	install := scriptInstall(t)
	got, err := runUpdateWith(t, installer, install, "linux", "0.368.0")
	if err != nil {
		t.Fatal(err)
	}
	if installer.calls != 1 || installer.executable != install.Executable || installer.version != "0.368.0" {
		t.Fatalf("installer = %+v", installer)
	}
	if !strings.Contains(got, "Updated vf 0.360.0 to 0.368.0") || !strings.Contains(got, "applies from the next command") {
		t.Fatalf("output:\n%s", got)
	}
}

func TestUpdateInstallsAPinnedVersionWithoutALookup(t *testing.T) {
	installer := &fakeInstaller{}
	install := scriptInstall(t)
	install.Version = "0.368.0"
	// The server reports 0.368.0 as the latest, so only --version can ask for 0.350.0.
	got, err := runUpdateWith(t, installer, install, "linux", "0.368.0", "--version", "v0.350.0", "--output-format", "json")
	if err != nil {
		t.Fatal(err)
	}
	var report update.Report
	if err := json.Unmarshal([]byte(got), &report); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, got)
	}
	if installer.version != "0.350.0" || !report.Updated || report.TargetVersion != "0.350.0" {
		t.Fatalf("installer = %+v, report = %+v", installer, report)
	}
}

func TestUpdateDoesNothingWhenUpToDate(t *testing.T) {
	install := scriptInstall(t)
	install.Version = "0.368.0"
	if got := runVFUpdate(t, install, "linux", "0.368.0"); !strings.Contains(got, "vf 0.368.0 is the latest version.") {
		t.Fatalf("output:\n%s", got)
	}
}

func TestUpdateCheckNeverReplacesTheBinary(t *testing.T) {
	got := runVFUpdate(t, scriptInstall(t), "linux", "0.368.0", "--check")
	if !strings.Contains(got, "/vf update --version 0.368.0") {
		t.Fatalf("output:\n%s", got)
	}
}

func TestUpdateOnlyPrintsTheCommandForOtherChannels(t *testing.T) {
	for _, install := range []update.Install{
		{Method: update.MethodNpmGlobal, PackageManager: update.PackageManagerNpm, Version: "0.360.0"},
		{Method: update.MethodHomebrew, Formula: "vf", Version: "0.360.0"},
		{Method: update.MethodGo, Version: "0.360.0"},
		{Method: update.MethodUnknown, Version: "0.360.0", Executable: "/opt/tools/vf"},
	} {
		if got := runVFUpdate(t, install, "linux", "0.368.0"); !strings.Contains(got, "Update with:") {
			t.Errorf("%s output:\n%s", install.Method, got)
		}
	}
}

func TestUpdateForceReplacesAnUnknownInstall(t *testing.T) {
	installer := &fakeInstaller{}
	install := update.Install{Method: update.MethodUnknown, Version: "0.360.0", Executable: t.TempDir() + "/vf"}
	if _, err := runUpdateWith(t, installer, install, "linux", "0.368.0", "--force"); err != nil {
		t.Fatal(err)
	}
	if installer.calls != 1 {
		t.Fatalf("installer = %+v, want one install", installer)
	}
}

func TestUpdateExplainsAnUnwritableDirectory(t *testing.T) {
	installer := &fakeInstaller{err: fmt.Errorf("%w: /usr/local/bin", update.ErrNotWritable)}
	install := scriptInstall(t)
	_, err := runUpdateWith(t, installer, install, "linux", "0.368.0")
	if !errors.Is(err, update.ErrNotWritable) || !strings.Contains(err.Error(), "sudo "+install.Executable+" update --force") {
		t.Fatalf("error = %v", err)
	}

	// A rollback that cannot write is retried as the same rollback.
	_, err = runUpdateWith(t, installer, install, "linux", "0.368.0", "--version", "0.350.0")
	if err == nil || !strings.Contains(err.Error(), "sudo "+install.Executable+" update --version 0.350.0 --force") {
		t.Fatalf("error = %v", err)
	}
}

func TestTheSudoHintQuotesAPathWithSpaces(t *testing.T) {
	installer := &fakeInstaller{err: fmt.Errorf("%w: /opt/my tools", update.ErrNotWritable)}
	install := update.Install{Method: update.MethodScript, Version: "0.360.0", Executable: "/opt/my tools/vf"}
	_, err := runUpdateWith(t, installer, install, "linux", "0.368.0")
	if err == nil || !strings.Contains(err.Error(), "sudo '/opt/my tools/vf' update --force") {
		t.Fatalf("error = %v", err)
	}
	_, err = runUpdateWith(t, installer, update.Install{Method: update.MethodScript, Version: "0.360.0", Executable: `C:\Program Files\vf\vf.exe`}, "windows", "0.368.0")
	if err == nil || !strings.Contains(err.Error(), `from a terminal run as administrator: & 'C:\Program Files\vf\vf.exe' update --force`) {
		t.Fatalf("error = %v", err)
	}
}

func TestUpdateRejectsAVersionThatIsNotARelease(t *testing.T) {
	_, err := runUpdateWith(t, &fakeInstaller{}, scriptInstall(t), "linux", "0.368.0", "--version", "latest")
	if err == nil || !strings.Contains(err.Error(), "not a release version") {
		t.Fatalf("error = %v", err)
	}
}

func TestUpdateCheckAndVersionAreExclusive(t *testing.T) {
	if _, err := runUpdateWith(t, &fakeInstaller{}, scriptInstall(t), "linux", "0.368.0", "--check", "--version", "0.368.0"); err == nil {
		t.Fatal("vf update --check --version succeeded")
	}
}

func TestUpdateKeepsAUnixBackupNamedLikeTheWindowsLeftover(t *testing.T) {
	install := scriptInstall(t)
	install.Version = "0.368.0"
	if err := os.WriteFile(install.Executable+".old", []byte("backup"), 0o755); err != nil {
		t.Fatal(err)
	}
	runVFUpdate(t, install, "linux", "0.368.0")
	if _, err := os.Stat(install.Executable + ".old"); err != nil {
		t.Fatalf("vf update removed %s.old on Linux: %v", install.Executable, err)
	}
}

func TestUpdateDryRunReplacesNothing(t *testing.T) {
	install := scriptInstall(t)
	got := runVFUpdate(t, install, "linux", "0.368.0", "--dry-run")
	if !strings.Contains(got, "Dry run: vf update would replace "+install.Executable+" with vf 0.368.0") {
		t.Fatalf("output:\n%s", got)
	}
}

func TestUpdateDryRunLeavesTheWindowsLeftoverAlone(t *testing.T) {
	install := scriptInstall(t)
	install.Version = "0.368.0"
	if err := os.WriteFile(install.Executable+".old", []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	runVFUpdate(t, install, "windows", "0.368.0", "--dry-run")
	if _, err := os.Stat(install.Executable + ".old"); err != nil {
		t.Fatalf("vf update --dry-run removed %s.old: %v", install.Executable, err)
	}
}

func TestUpdateCheckWithForceKeepsForceInTheCommand(t *testing.T) {
	install := update.Install{Method: update.MethodUnknown, Version: "0.360.0", Executable: "/opt/tools/vf"}
	got := runVFUpdate(t, install, "linux", "0.368.0", "--check", "--force")
	if !strings.Contains(got, "/opt/tools/vf update --version 0.368.0 --force") {
		t.Fatalf("output:\n%s", got)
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
