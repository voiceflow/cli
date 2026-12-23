package update

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// notifyFixture is a Notifier's world: version sources, a clock and a state
// file that persist across the runs a test makes.
type notifyFixture struct {
	t         *testing.T
	checker   *Checker
	requests  atomic.Int32
	statePath string
	now       time.Time
	github    string
	npm       string
}

func newNotifyFixture(t *testing.T) *notifyFixture {
	f := &notifyFixture{
		t:         t,
		statePath: filepath.Join(t.TempDir(), "update-state.json"),
		now:       time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC),
		github:    "0.368.0",
		npm:       "0.368.0",
	}
	f.checker = testChecker(t, func(w http.ResponseWriter, r *http.Request) {
		f.requests.Add(1)
		switch {
		case strings.HasSuffix(r.URL.Path, "/releases/latest"):
			http.Redirect(w, r, "https://github.com/voiceflow/cli/releases/tag/v"+f.github, http.StatusFound)
		case strings.HasPrefix(r.URL.Path, "/npm/"):
			_, _ = w.Write([]byte(`{"version":"` + f.npm + `"}`))
		default:
			_, _ = w.Write([]byte(`{"Version":"v` + f.github + `"}`))
		}
	})
	return f
}

// fakeInstaller records an install and fails with err.
type fakeInstaller struct {
	calls   int
	version string
	err     error
}

func (i *fakeInstaller) Install(_ context.Context, _, version string) error {
	i.calls++
	i.version = version
	return i.err
}

// runResult is what one run of vf printed and did.
type runResult struct {
	stderr    string
	installer *fakeInstaller
}

// run is one run of vf: a Notifier started and finished with opts, whose
// Stdin is answer when the run is interactive.
func (f *notifyFixture) run(install Install, interactive bool, answer string, installErr error) runResult {
	f.t.Helper()
	installer := &fakeInstaller{err: installErr}
	n := &Notifier{
		Install:   install,
		GOOS:      "linux",
		StatePath: f.statePath,
		Checker:   f.checker,
		Installer: installer,
		Now:       func() time.Time { return f.now },
	}
	n.Start(context.Background())
	// Let a lookup finish, as a command that runs longer than it would.
	if n.done != nil {
		<-n.done
	}
	var stderr bytes.Buffer
	n.Finish(context.Background(), FinishOptions{
		Interactive: interactive,
		Stdin:       strings.NewReader(answer),
		Stderr:      &stderr,
	})
	return runResult{stderr: stderr.String(), installer: installer}
}

func scriptAt(version string) Install {
	return Install{Method: MethodScript, Version: version, Executable: "/usr/local/bin/vf"}
}

func TestNoticeIsPrintedOncePerInterval(t *testing.T) {
	f := newNotifyFixture(t)
	got := f.run(scriptAt("0.360.0"), false, "", nil)
	if !strings.Contains(got.stderr, "vf 0.368.0 is available (you have 0.360.0). Update with: /usr/local/bin/vf update --version 0.368.0") {
		t.Fatalf("stderr = %q", got.stderr)
	}

	f.now = f.now.Add(time.Hour)
	if got := f.run(scriptAt("0.360.0"), false, "", nil); got.stderr != "" {
		t.Fatalf("notice repeated within the interval: %q", got.stderr)
	}
	if f.requests.Load() != 1 {
		t.Fatalf("%d lookups, want 1: the cached version should be used within the interval", f.requests.Load())
	}

	f.now = f.now.Add(CheckInterval)
	if got := f.run(scriptAt("0.360.0"), false, "", nil); !strings.Contains(got.stderr, "is available") {
		t.Fatalf("notice not repeated after the interval: %q", got.stderr)
	}
	if f.requests.Load() != 2 {
		t.Fatalf("%d lookups, want 2: a stale cache should be refreshed", f.requests.Load())
	}
}

func TestNothingIsPrintedWhenUpToDateOrAfterAFailure(t *testing.T) {
	f := newNotifyFixture(t)
	if got := f.run(scriptAt("0.368.0"), true, "y\n", nil); got.stderr != "" || got.installer.calls != 0 {
		t.Fatalf("up to date: stderr %q, installs %d", got.stderr, got.installer.calls)
	}

	installer := &fakeInstaller{}
	n := &Notifier{Install: scriptAt("0.360.0"), GOOS: "linux", StatePath: f.statePath, Checker: f.checker, Installer: installer, Now: func() time.Time { return f.now }}
	n.Start(context.Background())
	var stderr bytes.Buffer
	n.Finish(context.Background(), FinishOptions{Failed: true, Interactive: true, Stdin: strings.NewReader("y\n"), Stderr: &stderr})
	if stderr.Len() != 0 || installer.calls != 0 {
		t.Fatalf("failed command: stderr %q, installs %d", stderr.String(), installer.calls)
	}
}

func TestNpmInstallsCompareAgainstTheNpmRegistry(t *testing.T) {
	f := newNotifyFixture(t)
	f.github, f.npm = "0.368.0", "0.331.0" // npm publishing lags (IN-4880)
	install := Install{Method: MethodNpmGlobal, PackageManager: PackageManagerNpm, Version: "0.340.0"}
	if got := f.run(install, true, "y\n", nil); got.stderr != "" {
		t.Fatalf("offered a version npm does not have: %q", got.stderr)
	}
}

func TestASourceChangeIsLookedUpAgain(t *testing.T) {
	f := newNotifyFixture(t)
	f.github, f.npm = "0.368.0", "0.331.0"
	f.run(scriptAt("0.368.0"), false, "", nil)

	// Same day, but now installed through npm: the GitHub version must not be used.
	install := Install{Method: MethodNpmGlobal, PackageManager: PackageManagerNpm, Version: "0.330.0"}
	got := f.run(install, false, "", nil)
	if !strings.Contains(got.stderr, "vf 0.331.0 is available") || f.requests.Load() != 2 {
		t.Fatalf("stderr %q after %d lookups", got.stderr, f.requests.Load())
	}
}

func TestAFailedLookupIsNotRetriedUntilTheIntervalPasses(t *testing.T) {
	f := newNotifyFixture(t)
	f.github = "not-a-version"
	f.run(scriptAt("0.360.0"), false, "", nil)
	f.run(scriptAt("0.360.0"), false, "", nil)
	if got := f.requests.Load(); got != 1 {
		t.Fatalf("%d lookups, want 1", got)
	}
	state := loadState(f.statePath)
	if state.CheckedAt.IsZero() || state.Source != SourceGitHub || state.LatestVersion != "" {
		t.Fatalf("state = %+v, want the failed check recorded", state)
	}
}

func TestDecliningSkipsThatVersionButNotTheNext(t *testing.T) {
	f := newNotifyFixture(t)
	got := f.run(scriptAt("0.360.0"), true, "n\n", nil)
	if !strings.Contains(got.stderr, "Update now? [Y/n]") || !strings.Contains(got.stderr, "Skipped vf 0.368.0") || got.installer.calls != 0 {
		t.Fatalf("stderr %q, installs %d", got.stderr, got.installer.calls)
	}

	// Skipped: neither a prompt nor a notice, even a day later.
	f.now = f.now.Add(2 * CheckInterval)
	if got := f.run(scriptAt("0.360.0"), true, "y\n", nil); got.stderr != "" {
		t.Fatalf("skipped version came back: %q", got.stderr)
	}
	if got := f.run(scriptAt("0.360.0"), false, "", nil); got.stderr != "" {
		t.Fatalf("skipped version came back as a notice: %q", got.stderr)
	}

	// A newer version is asked about.
	f.github = "0.369.0"
	f.now = f.now.Add(2 * CheckInterval)
	if got := f.run(scriptAt("0.360.0"), true, "n\n", nil); !strings.Contains(got.stderr, "vf 0.369.0 is available (you have 0.360.0). Update now?") {
		t.Fatalf("newer version not asked about: %q", got.stderr)
	}
}

func TestEachVersionIsAskedAboutOnce(t *testing.T) {
	f := newNotifyFixture(t)
	// No answer (end of input) is not a "no", but it still counts as asked.
	got := f.run(scriptAt("0.360.0"), true, "", nil)
	if !strings.Contains(got.stderr, "Update now?") || got.installer.calls != 0 {
		t.Fatalf("stderr %q, installs %d", got.stderr, got.installer.calls)
	}
	f.now = f.now.Add(2 * CheckInterval)
	got = f.run(scriptAt("0.360.0"), true, "y\n", nil)
	if strings.Contains(got.stderr, "Update now?") || !strings.Contains(got.stderr, "Update with:") {
		t.Fatalf("asked twice, or no notice instead: %q", got.stderr)
	}
}

func TestAcceptingUpdatesAScriptInstall(t *testing.T) {
	for _, answer := range []string{"\n", "y\n", "YES\n"} {
		f := newNotifyFixture(t)
		got := f.run(scriptAt("0.360.0"), true, answer, nil)
		if got.installer.calls != 1 || got.installer.version != "0.368.0" ||
			!strings.Contains(got.stderr, "Updated vf to 0.368.0. The update applies from the next run.") {
			t.Fatalf("answer %q: stderr %q, installer %+v", answer, got.stderr, got.installer)
		}
	}
}

func TestAcceptingWithAnUnwritableDirectoryPrintsTheCommand(t *testing.T) {
	f := newNotifyFixture(t)
	got := f.run(scriptAt("0.360.0"), true, "y\n", fmt.Errorf("%w: /usr/local/bin", ErrNotWritable))
	if !strings.Contains(got.stderr, "To update, run: sudo /usr/local/bin/vf update --version 0.368.0 --force") {
		t.Fatalf("stderr = %q", got.stderr)
	}
}

func TestAcceptingWhenTheUpdateFailsSaysHowToRetry(t *testing.T) {
	f := newNotifyFixture(t)
	got := f.run(scriptAt("0.360.0"), true, "y\n", errors.New("checksum mismatch"))
	if !strings.Contains(got.stderr, "Could not update vf: checksum mismatch") || !strings.Contains(got.stderr, "/usr/local/bin/vf update --version 0.368.0") {
		t.Fatalf("stderr = %q", got.stderr)
	}
}

func TestAcceptingPrintsTheCommandForEveryOtherChannel(t *testing.T) {
	for _, tc := range []struct {
		install Install
		command string
	}{
		{Install{Method: MethodNpmGlobal, PackageManager: PackageManagerNpm}, "npm install -g @voiceflow/cli@0.368.0"},
		{Install{Method: MethodNpmGlobal, PackageManager: PackageManagerPnpm}, "pnpm add -g @voiceflow/cli@0.368.0"},
		{Install{Method: MethodNpmGlobal, PackageManager: PackageManagerYarn}, "yarn global add @voiceflow/cli@0.368.0"},
		{Install{Method: MethodNpmGlobal, PackageManager: PackageManagerBun}, "bun add -g @voiceflow/cli@0.368.0"},
		{Install{Method: MethodNpmGlobal, PackageManager: PackageManagerVolta}, "volta install @voiceflow/cli@0.368.0"},
		{Install{Method: MethodGo}, "go install github.com/voiceflow/cli/cmd/vf@v0.368.0"},
		{Install{Method: MethodHomebrew, Formula: "vf"}, "brew upgrade vf"},
		{Install{Method: MethodNpx, PackageManager: PackageManagerNpm}, "npx -y @voiceflow/cli@0.368.0"},
		{Install{Method: MethodNpmLocal, PackageManager: PackageManagerNpm, ProjectDir: "/p"}, "npm install @voiceflow/cli@0.368.0"},
		{Install{Method: MethodUnknown, Executable: "/opt/tools/vf"}, "VF_INSTALL_DIR=/opt/tools VF_VERSION=v0.368.0 bash"},
	} {
		f := newNotifyFixture(t)
		tc.install.Version = "0.360.0"
		got := f.run(tc.install, true, "y\n", nil)
		if got.installer.calls != 0 {
			t.Errorf("%s/%s: vf replaced itself", tc.install.Method, tc.install.PackageManager)
		}
		if !strings.Contains(got.stderr, "To update, run: "+tc.command) && !strings.Contains(got.stderr, tc.command) {
			t.Errorf("%s/%s: stderr %q does not hold %q", tc.install.Method, tc.install.PackageManager, got.stderr, tc.command)
		}
		if !strings.Contains(got.stderr, "The update applies from the next run.") {
			t.Errorf("%s/%s: stderr %q does not say when the update applies", tc.install.Method, tc.install.PackageManager, got.stderr)
		}
	}
}

func TestALookupThatOutlivesTheCommandIsNotRetried(t *testing.T) {
	f := newNotifyFixture(t)
	release := make(chan struct{})
	var requests atomic.Int32
	f.checker = testChecker(t, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		<-release // slower than the command and its exit wait
	})
	// Registered after the server's Close, so it runs first: Close waits for
	// the blocked handler.
	t.Cleanup(func() { close(release) })

	for range 2 {
		n := &Notifier{Install: scriptAt("0.360.0"), GOOS: "linux", StatePath: f.statePath, Checker: f.checker, Now: func() time.Time { return f.now }}
		n.Start(context.Background())
		var stderr bytes.Buffer
		n.Finish(context.Background(), FinishOptions{Stdin: strings.NewReader(""), Stderr: &stderr})
		f.now = f.now.Add(time.Minute)
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("%d lookups, want 1: the first attempt should count as the day's check", got)
	}
}

func TestTheNoticeSaysWhereToUpdateAProjectDependency(t *testing.T) {
	f := newNotifyFixture(t)
	install := Install{Method: MethodNpmLocal, PackageManager: PackageManagerNpm, ProjectDir: "/Users/ada/code/bot", Version: "0.360.0"}
	got := f.run(install, false, "", nil)
	if !strings.Contains(got.stderr, "Update with: npm install @voiceflow/cli@0.368.0") || !strings.Contains(got.stderr, "/Users/ada/code/bot") {
		t.Fatalf("stderr = %q", got.stderr)
	}
}

func TestOverlappingCommandsAskAboutAVersionOnce(t *testing.T) {
	f := newNotifyFixture(t)
	f.run(scriptAt("0.360.0"), false, "", nil) // the day's lookup and notice
	f.now = f.now.Add(time.Hour)

	// Two commands load the same state, then finish one after the other.
	newNotifier := func() *Notifier {
		n := &Notifier{Install: scriptAt("0.360.0"), GOOS: "linux", StatePath: f.statePath, Checker: f.checker, Installer: &fakeInstaller{}, Now: func() time.Time { return f.now }}
		n.Start(context.Background())
		return n
	}
	first, second := newNotifier(), newNotifier()

	var firstErr, secondErr bytes.Buffer
	first.Finish(context.Background(), FinishOptions{Interactive: true, Stdin: strings.NewReader("n\n"), Stderr: &firstErr})
	second.Finish(context.Background(), FinishOptions{Interactive: true, Stdin: strings.NewReader("y\n"), Stderr: &secondErr})

	if !strings.Contains(firstErr.String(), "Skipped vf 0.368.0") {
		t.Fatalf("first stderr = %q", firstErr.String())
	}
	if secondErr.Len() != 0 {
		t.Fatalf("the second command asked again or lost the no: %q", secondErr.String())
	}
	if state := loadState(f.statePath); state.SkippedVersion != "0.368.0" {
		t.Fatalf("state = %+v, want 0.368.0 skipped", state)
	}
}

// promptWith runs one interactive Notifier for a script install with 0.368.0
// available, its stdin stdin, and returns what it printed and the installer.
func (f *notifyFixture) promptWith(stdin io.Reader, flush func()) runResult {
	f.t.Helper()
	installer := &fakeInstaller{}
	n := &Notifier{Install: scriptAt("0.360.0"), GOOS: "linux", StatePath: f.statePath, Checker: f.checker, Installer: installer, Now: func() time.Time { return f.now }}
	n.Start(context.Background())
	if n.done != nil {
		<-n.done
	}
	var stderr bytes.Buffer
	n.Finish(context.Background(), FinishOptions{Interactive: true, Stdin: stdin, Stderr: &stderr, FlushInput: flush})
	return runResult{stderr: stderr.String(), installer: installer}
}

// flushedReader is terminal input holding an Enter typed while the command
// ran, which FlushInput discards.
type flushedReader struct {
	typedAhead string
	flushed    bool
}

func (r *flushedReader) Read(p []byte) (int, error) {
	if r.flushed || r.typedAhead == "" {
		return 0, io.EOF
	}
	n := copy(p, r.typedAhead)
	r.typedAhead = r.typedAhead[n:]
	return n, nil
}

func TestInputTypedBeforeThePromptIsNotAnAnswer(t *testing.T) {
	f := newNotifyFixture(t)
	stdin := &flushedReader{typedAhead: "\n"}
	got := f.promptWith(stdin, func() { stdin.flushed = true })
	if got.installer.calls != 0 || !strings.Contains(got.stderr, "Update now? [Y/n]") {
		t.Fatalf("stderr %q, installs %d", got.stderr, got.installer.calls)
	}
}

func TestAPromptLeftUnansweredLeavesTheUpdateToTheNotice(t *testing.T) {
	for name, setup := range map[string]func(t *testing.T){
		"Ctrl-C": func(t *testing.T) {
			previous := promptInterrupts
			t.Cleanup(func() { promptInterrupts = previous })
			promptInterrupts = func() (<-chan os.Signal, func()) {
				c := make(chan os.Signal, 1)
				c <- os.Interrupt
				return c, func() {}
			}
		},
		"the time limit": func(t *testing.T) {
			previous := promptTimeout
			t.Cleanup(func() { promptTimeout = previous })
			promptTimeout = 10 * time.Millisecond
		},
	} {
		t.Run(name, func(t *testing.T) {
			setup(t)
			f := newNotifyFixture(t)
			// A reader that never answers, as a person who walked away.
			stdin, writer := io.Pipe()
			t.Cleanup(func() { _ = writer.Close() })
			got := f.promptWith(stdin, nil)
			if got.installer.calls != 0 || strings.Contains(got.stderr, "Skipped") {
				t.Fatalf("stderr %q, installs %d", got.stderr, got.installer.calls)
			}
			if state := loadState(f.statePath); state.SkippedVersion != "" || state.PromptedVersion != "0.368.0" {
				t.Fatalf("state = %+v", state)
			}
			if got := f.run(scriptAt("0.360.0"), false, "", nil); !strings.Contains(got.stderr, "Update with:") {
				t.Fatalf("no notice after an unanswered prompt: %q", got.stderr)
			}
		})
	}
}
