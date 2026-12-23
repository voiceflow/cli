package update

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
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
	// root is what the package manager prints when asked where global
	// packages go; empty fails the query.
	root    string
	queries []string
}

func (r *fakeRunner) Run(_ context.Context, name string, args ...string) error {
	r.runs = append(r.runs, append([]string{name}, args...))
	return r.runErr
}

func (r *fakeRunner) Output(_ context.Context, name string, args ...string) (string, error) {
	if strings.Join(args, " ") == "version" {
		r.versionOf = name
		return r.version, nil
	}
	r.queries = append(r.queries, strings.Join(append([]string{name}, args...), " "))
	if r.root == "" {
		return "", errors.New("exit status 1")
	}
	if strings.HasPrefix(name, "bun") {
		return r.root + "\n", nil
	}
	return "a warning first\n" + r.root + "\n", nil
}

func (r *fakeRunner) LookPath(name string) (string, error) {
	if name != "vf" || r.vf == "" {
		return "", errors.New("not found")
	}
	return r.vf, nil
}

// globalInstall is a global install by manager in that manager's layout,
// under a temporary prefix. It sets runner to answer the manager's global
// root query with that prefix, and returns the node_modules directory, which
// the test can make unwritable.
func globalInstall(t *testing.T, manager string, runner *fakeRunner) (Install, string) {
	t.Helper()
	prefix := t.TempDir()
	var nodeModules, binary string
	switch manager {
	case PackageManagerPnpm:
		nodeModules = filepath.Join(prefix, "global", "5", "node_modules")
		binary = filepath.Join(nodeModules, ".pnpm", "@voiceflow+cli-linux-x64@0.360.0", "node_modules", "@voiceflow", "cli-linux-x64", "bin", "vf")
		runner.root = nodeModules
	case PackageManagerYarn:
		nodeModules = filepath.Join(prefix, "yarn", "global", "node_modules")
		runner.root = filepath.Dir(nodeModules)
	case PackageManagerBun:
		nodeModules = filepath.Join(prefix, ".bun", "install", "global", "node_modules")
		runner.root = filepath.Join(prefix, ".bun", "install", "global") + " node_modules (2)\n└── @voiceflow/cli@0.360.0"
	default:
		nodeModules = filepath.Join(prefix, "lib", "node_modules")
		runner.root = nodeModules
	}
	if binary == "" {
		binary = filepath.Join(nodeModules, "@voiceflow", "cli-linux-x64", "bin", "vf")
	}
	if err := os.MkdirAll(filepath.Dir(binary), 0o755); err != nil {
		t.Fatal(err)
	}
	// The runs simulate Linux, so the path is too, even on Windows.
	return Install{Method: MethodNpmGlobal, PackageManager: manager, Version: "0.360.0", Executable: filepath.ToSlash(binary)}, nodeModules
}

func TestAcceptingRunsTheGlobalPackageManager(t *testing.T) {
	for manager, tc := range map[string]struct{ query, command string }{
		PackageManagerNpm:  {"npm root -g", "npm install -g @voiceflow/cli@0.368.0"},
		PackageManagerPnpm: {"pnpm root -g", "pnpm add -g @voiceflow/cli@0.368.0"},
		PackageManagerYarn: {"yarn global dir", "yarn global add @voiceflow/cli@0.368.0"},
		PackageManagerBun:  {"bun pm ls -g", "bun add -g @voiceflow/cli@0.368.0"},
	} {
		command := tc.command
		t.Run(manager, func(t *testing.T) {
			f := newNotifyFixture(t)
			f.github, f.npm = "0.368.0", "0.368.0"
			runner := &fakeRunner{vf: "/usr/local/bin/vf", version: "vf 0.368.0\nBuilt: 2026-12-16\n"}
			f.runner = runner
			install, _ := globalInstall(t, manager, runner)
			got := f.run(install, true, "\n", nil)

			if len(runner.runs) != 1 || strings.Join(runner.runs[0], " ") != command {
				t.Fatalf("ran %v, want %q", runner.runs, command)
			}
			if len(runner.queries) != 1 || runner.queries[0] != tc.query {
				t.Fatalf("asked %v, want %q", runner.queries, tc.query)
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
	install, _ := globalInstall(t, PackageManagerNpm, runner)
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
	install, _ := globalInstall(t, PackageManagerPnpm, runner)
	f.run(install, true, "n\n", nil)
	if len(runner.runs) != 0 {
		t.Fatalf("ran %v", runner.runs)
	}
}

func TestAFailedPackageManagerRunPrintsTheCommandAndStaysQuiet(t *testing.T) {
	f := newNotifyFixture(t)
	runner := &fakeRunner{runErr: errors.New("exit status 1")}
	f.runner = runner
	install, _ := globalInstall(t, PackageManagerNpm, runner)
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

func TestAPackageManagerThatInstallsElsewhereIsNotRun(t *testing.T) {
	other := filepath.Join(t.TempDir(), "node-22", "lib", "node_modules")
	for name, tc := range map[string]struct {
		manager, root, command string
	}{
		"another npm prefix":     {PackageManagerNpm, other, "npm install -g @voiceflow/cli@0.368.0"},
		"no answer (Yarn Berry)": {PackageManagerYarn, "", "yarn global add @voiceflow/cli@0.368.0"},
		"another bun folder":     {PackageManagerBun, filepath.Dir(other) + " node_modules (1)", "bun add -g @voiceflow/cli@0.368.0"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newNotifyFixture(t)
			runner := &fakeRunner{}
			f.runner = runner
			install, _ := globalInstall(t, tc.manager, runner)
			runner.root = tc.root
			got := f.run(install, true, "y\n", nil)
			if len(runner.runs) != 0 {
				t.Fatalf("ran %v", runner.runs)
			}
			if !strings.Contains(got.stderr, "but this vf is at "+install.Executable) ||
				!strings.Contains(got.stderr, "run this with the "+tc.manager+" that installed it: "+tc.command) {
				t.Fatalf("stderr = %q", got.stderr)
			}
			if tc.root != "" && !strings.Contains(got.stderr, "installs global packages in "+other) {
				t.Fatalf("stderr = %q", got.stderr)
			}
		})
	}
}

func TestAnUnwritableGlobalDirectoryIsNotRunWithSudo(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a directory the test cannot write to")
	}
	f := newNotifyFixture(t)
	runner := &fakeRunner{}
	f.runner = runner
	install, nodeModules := globalInstall(t, PackageManagerNpm, runner)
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

func TestAReadOnlyNpmBinIsNotRunWithSudo(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a directory the test cannot write to")
	}
	f := newNotifyFixture(t)
	runner := &fakeRunner{}
	f.runner = runner
	install, nodeModules := globalInstall(t, PackageManagerNpm, runner)
	bin := filepath.Join(filepath.Dir(filepath.Dir(nodeModules)), "bin")
	if err := os.Mkdir(bin, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(bin, 0o755) })

	got := f.run(install, true, "y\n", nil)
	if len(runner.runs) != 0 {
		t.Fatalf("ran %v", runner.runs)
	}
	if !strings.Contains(got.stderr, "npm cannot write to "+bin) || !strings.Contains(got.stderr, "To update, run: npm install -g @voiceflow/cli@0.368.0") {
		t.Fatalf("stderr = %q", got.stderr)
	}
}

func TestAReadOnlyFileSystemRefusesWrites(t *testing.T) {
	for err, want := range map[error]bool{
		&os.PathError{Op: "open", Path: "/ro/x", Err: syscall.EROFS}:  true,
		&os.PathError{Op: "open", Path: "/ro/x", Err: syscall.EACCES}: true,
		&os.PathError{Op: "open", Path: "/ro/x", Err: syscall.ENOSPC}: false,
	} {
		if got := refusesWrites(err); got != want {
			t.Errorf("refusesWrites(%v) = %v, want %v", err, got, want)
		}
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
			install, _ := globalInstall(t, PackageManagerNpm, tc.runner)
			if got := f.run(install, true, "y\n", nil); !strings.Contains(got.stderr, tc.want) {
				t.Fatalf("stderr = %q", got.stderr)
			}
		})
	}

	// With no vf on PATH, the install's own binary is checked.
	f := newNotifyFixture(t)
	runner := &fakeRunner{version: "vf 0.368.0\n"}
	f.runner = runner
	install, _ := globalInstall(t, PackageManagerBun, runner)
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
