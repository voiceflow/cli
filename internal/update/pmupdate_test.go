package update

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// fakeRunner records the commands vf runs instead of running them.
type fakeRunner struct {
	runs   [][]string
	runErr error
	// vf is the path LookPath returns for vf; empty means vf is not on PATH.
	vf string
	// version is what the updated vf's version command prints.
	version string
	// versionOf is the binary the version command ran.
	versionOf string
}

func (r *fakeRunner) Run(_ context.Context, name string, args ...string) error {
	r.runs = append(r.runs, append([]string{name}, args...))
	return r.runErr
}

func (r *fakeRunner) Output(_ context.Context, name string, args ...string) (string, error) {
	if strings.Join(args, " ") != "version" {
		return "", errors.New("unexpected command")
	}
	r.versionOf = name
	return r.version, nil
}

func (r *fakeRunner) LookPath(name string) (string, error) {
	if name != "vf" || r.vf == "" {
		return "", errors.New("not found")
	}
	return r.vf, nil
}

// globalInstall is a global install by manager, under a node_modules
// directory in a temporary prefix that the test can make unwritable.
func globalInstall(t *testing.T, manager string) (Install, string) {
	t.Helper()
	nodeModules := filepath.Join(t.TempDir(), "lib", "node_modules")
	binary := filepath.Join(nodeModules, "@voiceflow", "cli-linux-x64", "bin", "vf")
	if err := os.MkdirAll(filepath.Dir(binary), 0o755); err != nil {
		t.Fatal(err)
	}
	return Install{Method: MethodNpmGlobal, PackageManager: manager, Version: "0.360.0", Executable: binary}, nodeModules
}

func TestAcceptingRunsTheGlobalPackageManager(t *testing.T) {
	for manager, command := range map[string]string{
		PackageManagerNpm:  "npm install -g @voiceflow/cli@0.368.0",
		PackageManagerPnpm: "pnpm add -g @voiceflow/cli@0.368.0",
		PackageManagerYarn: "yarn global add @voiceflow/cli@0.368.0",
		PackageManagerBun:  "bun add -g @voiceflow/cli@0.368.0",
	} {
		t.Run(manager, func(t *testing.T) {
			f := newNotifyFixture(t)
			f.github, f.npm = "0.368.0", "0.368.0"
			runner := &fakeRunner{vf: "/usr/local/bin/vf", version: "vf 0.368.0\nBuilt: 2026-12-16\n"}
			f.runner = runner
			install, _ := globalInstall(t, manager)
			got := f.run(install, true, "\n", nil)

			if len(runner.runs) != 1 || strings.Join(runner.runs[0], " ") != command {
				t.Fatalf("ran %v, want %q", runner.runs, command)
			}
			if got.installer.calls != 0 {
				t.Fatal("vf replaced itself as well")
			}
			if runner.versionOf != "/usr/local/bin/vf" {
				t.Fatalf("checked the version of %q, want the vf on PATH", runner.versionOf)
			}
			if !strings.Contains(got.stderr, "Running: "+command) || !strings.Contains(got.stderr, "Updated vf to 0.368.0.") {
				t.Fatalf("stderr = %q", got.stderr)
			}
		})
	}
}

func TestNothingIsRunWithoutAPrompt(t *testing.T) {
	// Not interactive covers --no-interactive, --agent-mode, CI and a
	// terminal that is not one; internal/cli tests each of those.
	f := newNotifyFixture(t)
	runner := &fakeRunner{}
	f.runner = runner
	install, _ := globalInstall(t, PackageManagerNpm)
	got := f.run(install, false, "y\n", nil)
	if len(runner.runs) != 0 {
		t.Fatalf("ran %v", runner.runs)
	}
	if !strings.Contains(got.stderr, "Update with: npm install -g @voiceflow/cli@0.368.0") {
		t.Fatalf("stderr = %q", got.stderr)
	}
}

func TestWindowsGlobalInstallsPrintTheCommand(t *testing.T) {
	f := newNotifyFixture(t)
	runner := &fakeRunner{}
	f.runner, f.goos = runner, "windows"
	install := Install{Method: MethodNpmGlobal, PackageManager: PackageManagerNpm, Version: "0.360.0", Executable: `C:\Users\ada\AppData\Roaming\npm\node_modules\@voiceflow\cli-win32-x64\bin\vf.exe`}
	got := f.run(install, true, "y\n", nil)
	if len(runner.runs) != 0 {
		t.Fatalf("ran %v", runner.runs)
	}
	if !strings.Contains(got.stderr, "To update, run: npm install -g @voiceflow/cli@0.368.0") {
		t.Fatalf("stderr = %q", got.stderr)
	}
}

func TestDecliningRunsNothing(t *testing.T) {
	f := newNotifyFixture(t)
	runner := &fakeRunner{}
	f.runner = runner
	install, _ := globalInstall(t, PackageManagerPnpm)
	f.run(install, true, "n\n", nil)
	if len(runner.runs) != 0 {
		t.Fatalf("ran %v", runner.runs)
	}
}

func TestAFailedPackageManagerRunPrintsTheCommandAndStaysQuiet(t *testing.T) {
	f := newNotifyFixture(t)
	runner := &fakeRunner{runErr: errors.New("exit status 1")}
	f.runner = runner
	install, _ := globalInstall(t, PackageManagerNpm)
	got := f.run(install, true, "y\n", nil)
	if !strings.Contains(got.stderr, "Could not update vf with npm (exit status 1). To update, run: npm install -g @voiceflow/cli@0.368.0") {
		t.Fatalf("stderr = %q", got.stderr)
	}
	if runner.versionOf != "" {
		t.Fatal("checked the version after a failed run")
	}

	// Neither a prompt nor a notice for that version until the next check.
	f.now = f.now.Add(time.Hour)
	if got := f.run(install, true, "y\n", nil); got.stderr != "" || len(runner.runs) != 1 {
		t.Fatalf("after a failure: stderr %q, runs %v", got.stderr, runner.runs)
	}
	f.now = f.now.Add(CheckInterval)
	if got := f.run(install, true, "y\n", nil); !strings.Contains(got.stderr, "Update with: npm install -g") || len(runner.runs) != 1 {
		t.Fatalf("after the next check: stderr %q, runs %v", got.stderr, runner.runs)
	}
}

func TestAnUnwritableGlobalDirectoryIsNotRunWithSudo(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a directory the test cannot write to")
	}
	f := newNotifyFixture(t)
	runner := &fakeRunner{}
	f.runner = runner
	install, nodeModules := globalInstall(t, PackageManagerNpm)
	if err := os.Chmod(nodeModules, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(nodeModules, 0o755) })

	got := f.run(install, true, "y\n", nil)
	if len(runner.runs) != 0 {
		t.Fatalf("ran %v", runner.runs)
	}
	if strings.Contains(got.stderr, "sudo npm") ||
		!strings.Contains(got.stderr, "npm cannot write to "+nodeModules) ||
		!strings.Contains(got.stderr, "To update, run: npm install -g @voiceflow/cli@0.368.0") ||
		!strings.Contains(got.stderr, npmPermissionsURL) {
		t.Fatalf("stderr = %q", got.stderr)
	}
}

func TestTheUpdatedVersionIsChecked(t *testing.T) {
	for name, tc := range map[string]struct {
		runner *fakeRunner
		want   string
	}{
		"another copy first on PATH": {&fakeRunner{vf: "/opt/old/vf", version: "vf 0.300.0\n"}, "npm finished, but /opt/old/vf reports vf 0.300.0, not 0.368.0."},
		"no version":                 {&fakeRunner{vf: "/usr/local/bin/vf", version: "boom"}, "npm finished, but /usr/local/bin/vf did not report its version."},
	} {
		t.Run(name, func(t *testing.T) {
			f := newNotifyFixture(t)
			f.runner = tc.runner
			install, _ := globalInstall(t, PackageManagerNpm)
			if got := f.run(install, true, "y\n", nil); !strings.Contains(got.stderr, tc.want) {
				t.Fatalf("stderr = %q", got.stderr)
			}
		})
	}

	// With no vf on PATH, the install's own binary is checked.
	f := newNotifyFixture(t)
	runner := &fakeRunner{version: "vf 0.368.0\n"}
	f.runner = runner
	install, _ := globalInstall(t, PackageManagerBun)
	if got := f.run(install, true, "y\n", nil); !strings.Contains(got.stderr, "Updated vf to 0.368.0.") || runner.versionOf != install.Executable {
		t.Fatalf("stderr %q, checked %q", got.stderr, runner.versionOf)
	}
}

func TestGlobalCommandIsOnlyForTheManagersVfRuns(t *testing.T) {
	for _, install := range []Install{
		{Method: MethodNpmGlobal, PackageManager: PackageManagerVolta},
		{Method: MethodNpmLocal, PackageManager: PackageManagerNpm},
		{Method: MethodNpx, PackageManager: PackageManagerNpm},
		{Method: MethodHomebrew, Formula: "vf"},
		{Method: MethodGo},
		{Method: MethodScript},
		{Method: MethodUnknown},
	} {
		if argv := globalCommand(install, "0.368.0"); argv != nil {
			t.Errorf("%s/%s: %v", install.Method, install.PackageManager, argv)
		}
	}
}

func TestGlobalPackageDir(t *testing.T) {
	for _, tc := range []struct{ goos, executable, want string }{
		{"linux", "/usr/local/lib/node_modules/@voiceflow/cli-linux-x64/bin/vf", filepath.Join("/usr/local/lib", "node_modules")},
		{"darwin", "/Users/ada/Library/pnpm/global/5/node_modules/.pnpm/@voiceflow+cli-darwin-arm64@0.360.0/node_modules/@voiceflow/cli-darwin-arm64/bin/vf", filepath.Join("/Users/ada/Library/pnpm/global/5", "node_modules")},
		{"linux", "/usr/local/bin/vf", ""},
	} {
		if got := globalPackageDir(tc.goos, tc.executable); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.executable, got, tc.want)
		}
	}
}
