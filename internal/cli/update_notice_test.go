package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/voiceflow/cli/internal/config"
	"github.com/voiceflow/cli/internal/output"
	"github.com/voiceflow/cli/internal/update"
)

// noticeEnv gives a test an interactive terminal, an empty HOME, no CI or
// agent variables, and a release install, so each test can change one thing.
func noticeEnv(t *testing.T, configYAML string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	for _, name := range []string{"CI", "VF_NO_UPDATE_CHECK", "VF_NO_UPDATE_PROMPT", "VF_OUTPUT_FORMAT", "CLAUDECODE", "CLAUDE_CODE", "FORCE_AGENT_MODE"} {
		t.Setenv(name, "")
	}
	if configYAML != "" {
		dir := filepath.Join(home, ".config", "vf")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(configYAML), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	config.Reset()
	if err := config.Init("vf", "VF"); err != nil {
		t.Fatal(err)
	}
	output.ResetAgentMode()
	output.InitAgentMode(&cobra.Command{})
	t.Cleanup(func() {
		config.Reset()
		output.ResetAgentMode()
	})

	previousTerminal, previousDetect, previousRunner := isTerminal, detectInstall, newCommandRunner
	t.Cleanup(func() { isTerminal, detectInstall, newCommandRunner = previousTerminal, previousDetect, previousRunner })
	isTerminal = func(*os.File) bool { return true }
	previousFlush := flushUpdateNoticeInput
	t.Cleanup(func() { flushUpdateNoticeInput = previousFlush })
	flushUpdateNoticeInput = func() {}
	newCommandRunner = func() update.CommandRunner { return &recordingRunner{} }
	detectInstall = func() (update.Install, string) {
		return update.Install{Method: update.MethodScript, Version: "0.360.0", Executable: "/usr/local/bin/vf"}, "linux"
	}
}

// commandWith returns a command with the global output flags, set by args.
func commandWith(t *testing.T, args ...string) *cobra.Command {
	t.Helper()
	cmd := &cobra.Command{Use: "list", RunE: func(*cobra.Command, []string) error { return nil }}
	cmd.Flags().String("output-format", "pretty", "")
	cmd.Flags().String("jq", "", "")
	if err := cmd.ParseFlags(args); err != nil {
		t.Fatal(err)
	}
	return cmd
}

func TestCanPromptInAnInteractiveTerminal(t *testing.T) {
	noticeEnv(t, "")
	if !canPromptForUpdate(commandWith(t)) {
		t.Fatal("no prompt in an interactive terminal")
	}
	if !canPromptForUpdate(commandWith(t, "--output-format", "table")) {
		t.Fatal("no prompt with table output, which is for people")
	}
}

func TestPromptIsSuppressed(t *testing.T) {
	for name, tc := range map[string]struct {
		config string
		env    map[string]string
		args   []string
		tty    func(*os.File) bool
	}{
		"VF_NO_UPDATE_PROMPT":      {env: map[string]string{"VF_NO_UPDATE_PROMPT": "1"}},
		"update.prompt: false":     {config: "update:\n  prompt: false\n"},
		"CI":                       {env: map[string]string{"CI": "true"}},
		"an AI agent":              {env: map[string]string{"CLAUDECODE": "1"}},
		"--jq":                     {args: []string{"--jq", ".id"}},
		"--output-format json":     {args: []string{"--output-format", "json"}},
		"--output-format toon":     {args: []string{"--output-format", "toon"}},
		"VF_OUTPUT_FORMAT=json":    {env: map[string]string{"VF_OUTPUT_FORMAT": "json"}},
		"stdin is not a terminal":  {tty: func(f *os.File) bool { return f != os.Stdin }},
		"stdout is not a terminal": {tty: func(f *os.File) bool { return f != os.Stdout }},
		"stderr is not a terminal": {tty: func(f *os.File) bool { return f != os.Stderr }},
		"no terminal at all":       {tty: func(*os.File) bool { return false }},
	} {
		t.Run(name, func(t *testing.T) {
			noticeEnv(t, tc.config)
			for key, value := range tc.env {
				t.Setenv(key, value)
			}
			output.ResetAgentMode()
			output.InitAgentMode(&cobra.Command{})
			if tc.tty != nil {
				isTerminal = tc.tty
			}
			if canPromptForUpdate(commandWith(t, tc.args...)) {
				t.Fatal("vf would prompt")
			}
		})
	}
}

func TestCIValuesThatMeanNo(t *testing.T) {
	noticeEnv(t, "")
	for _, value := range []string{"0", "false", "FALSE"} {
		t.Setenv("CI", value)
		if !canPromptForUpdate(commandWith(t)) {
			t.Errorf("CI=%s suppressed the prompt", value)
		}
	}
}

// unreachableChecker points every lookup at nothing, so a test never reaches
// the network.
func unreachableChecker() *update.Checker {
	checker := update.NewChecker()
	checker.GitHubURL = "http://127.0.0.1:1/unreachable"
	checker.NpmURL = "http://127.0.0.1:1/unreachable"
	checker.GoProxyURL = "http://127.0.0.1:1/unreachable"
	return checker
}

// stubUnreachableChecker makes vf use unreachableChecker.
func stubUnreachableChecker(t *testing.T) {
	previousChecker := newUpdateChecker
	t.Cleanup(func() { newUpdateChecker = previousChecker })
	newUpdateChecker = unreachableChecker
}

// realRoot returns the real command tree, so commands are found the way vf
// finds them.
func realRoot(t *testing.T) *cobra.Command {
	t.Helper()
	root, err := NewRootCommand()
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func TestUpdateCheckIsOff(t *testing.T) {
	for name, tc := range map[string]struct {
		config string
		env    map[string]string
		args   []string
		dev    bool
	}{
		"VF_NO_UPDATE_CHECK":              {env: map[string]string{"VF_NO_UPDATE_CHECK": "true"}},
		"update.check: false":             {config: "update:\n  check: false\n"},
		"a development build":             {dev: true},
		"vf update":                       {args: []string{"update", "--check"}},
		"vf update after a global flag":   {args: []string{"--output-format", "json", "update", "--check"}},
		"vf completion":                   {args: []string{"completion", "zsh"}},
		"vf completion after a flag":      {args: []string{"-o", "json", "completion", "bash"}},
		"shell completion":                {args: []string{"__complete", "pro"}},
		"vf explore, which checks itself": {args: []string{"explore"}},
		"--dry-run":                       {args: []string{"project", "list", "--dry-run"}},
		"--dry-run=true":                  {args: []string{"--dry-run=true", "project", "list"}},
		"--dry-run=t":                     {args: []string{"project", "list", "--dry-run=t"}},
		"--dry-run after --dry-run=false": {args: []string{"project", "list", "--dry-run=false", "--dry-run"}},
		"CI":                              {env: map[string]string{"CI": "true"}},
		"no home directory":               {env: map[string]string{"HOME": "", "USERPROFILE": ""}},
		"bare vf":                         {args: []string{}},
		"--help":                          {args: []string{"project", "list", "--help"}},
		"-h":                              {args: []string{"-h"}},
		"vf help":                         {args: []string{"help", "project"}},
	} {
		t.Run(name, func(t *testing.T) {
			noticeEnv(t, tc.config)
			stubUnreachableChecker(t)
			for key, value := range tc.env {
				t.Setenv(key, value)
			}
			if tc.dev {
				detectInstall = func() (update.Install, string) {
					return update.Install{Method: update.MethodDev, Version: "0.2.367"}, "linux"
				}
			}
			args := tc.args
			if args == nil {
				args = []string{"project", "list"}
			}
			if notifier := startUpdateNotice(realRoot(t), args); notifier != nil {
				t.Fatal("the update check started")
			}
		})
	}
}

func TestUpdateCheckStarts(t *testing.T) {
	for name, args := range map[string][]string{
		"an ordinary command":                    {"project", "list"},
		"a nested command named update":          {"agent", "update", "--project-id", "p"},
		"--dry-run=false":                        {"project", "list", "--dry-run=false"},
		"--dry-run=false after --dry-run":        {"project", "list", "--dry-run", "--dry-run=false"},
		"--dry-run after the end of flags":       {"project", "list", "--", "--dry-run"},
		"--help after the end of flags":          {"project", "list", "--", "--help"},
		"an unknown command, which still checks": {"no-such-command"},
	} {
		t.Run(name, func(t *testing.T) {
			noticeEnv(t, "")
			stubUnreachableChecker(t)
			if notifier := startUpdateNotice(realRoot(t), args); notifier == nil {
				t.Fatal("the update check did not start")
			}
		})
	}
}

// recordingRunner records the package manager commands vf would run. root
// is npm's global node_modules.
type recordingRunner struct {
	root string
	runs []string
}

func (r *recordingRunner) Run(_ context.Context, name string, args ...string) error {
	r.runs = append(r.runs, strings.Join(append([]string{name}, args...), " "))
	return nil
}

func (r *recordingRunner) Output(_ context.Context, name string, args ...string) (string, error) {
	if name == "npm" {
		return r.root + "\n", nil
	}
	return "vf 0.368.0\n", nil
}

func (r *recordingRunner) LookPath(string) (string, error) { return "/usr/local/bin/vf", nil }

// finishWithUpdateAvailable runs finishUpdateNotice after cmd with 0.368.0
// already known for an npm global install, a person answering y, and returns
// what it printed and the commands it ran.
func finishWithUpdateAvailable(t *testing.T, cmd *cobra.Command) (string, []string) {
	t.Helper()
	home, _ := os.UserHomeDir()
	statePath := update.StatePath(home)
	if err := os.MkdirAll(filepath.Dir(statePath), 0o700); err != nil {
		t.Fatal(err)
	}
	// The source matches the npm install below, so nothing is looked up.
	state := `{"checkedAt":"` + time.Now().UTC().Format(time.RFC3339) + `","source":"npm","latestVersion":"0.368.0"}`
	if err := os.WriteFile(statePath, []byte(state), 0o600); err != nil {
		t.Fatal(err)
	}
	nodeModules := filepath.Join(t.TempDir(), "lib", "node_modules")
	if err := os.MkdirAll(nodeModules, 0o755); err != nil {
		t.Fatal(err)
	}
	// The notifier simulates Linux, so the path is too, even on Windows.
	executable := filepath.ToSlash(filepath.Join(nodeModules, "@voiceflow", "cli-linux-x64", "bin", "vf"))
	notifier := &update.Notifier{
		Install:   update.Install{Method: update.MethodNpmGlobal, PackageManager: update.PackageManagerNpm, Version: "0.360.0", Executable: executable},
		GOOS:      "linux",
		StatePath: statePath,
		Checker:   unreachableChecker(),
		Runner:    &recordingRunner{root: nodeModules},
	}
	notifier.Start(context.Background())

	var stderr bytes.Buffer
	previousIn, previousErr := updateNoticeStdin, updateNoticeStderr
	t.Cleanup(func() { updateNoticeStdin, updateNoticeStderr = previousIn, previousErr })
	updateNoticeStdin, updateNoticeStderr = strings.NewReader("y\n"), &stderr
	finishUpdateNotice(notifier, cmd, nil)
	return stderr.String(), notifier.Runner.(*recordingRunner).runs
}

// executedCommand returns a command that ran under a root with the global
// flags, set by args.
func executedCommand(t *testing.T, args ...string) *cobra.Command {
	t.Helper()
	root := &cobra.Command{Use: "vf"}
	for _, name := range []string{"dry-run", "no-interactive", "agent-mode"} {
		root.PersistentFlags().Bool(name, false, "")
	}
	root.PersistentFlags().String("output-format", "pretty", "")
	root.PersistentFlags().String("jq", "", "")
	var ran *cobra.Command
	root.AddCommand(&cobra.Command{Use: "list", RunE: func(cmd *cobra.Command, _ []string) error { ran = cmd; return nil }})
	root.SetArgs(append([]string{"list"}, args...))
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	return ran
}

func TestFinishPromptsInAnInteractiveTerminal(t *testing.T) {
	noticeEnv(t, "")
	got, runs := finishWithUpdateAvailable(t, executedCommand(t))
	if !strings.Contains(got, "Update now? [Y/n]") || !strings.Contains(got, "Updated vf to 0.368.0.") {
		t.Fatalf("stderr = %q", got)
	}
	if len(runs) != 1 || runs[0] != "npm install -g @voiceflow/cli@0.368.0" {
		t.Fatalf("ran %q", runs)
	}
}

func TestFinishFallsBackToTheNotice(t *testing.T) {
	for name, args := range map[string][]string{
		"--no-interactive": {"--no-interactive"},
		"--agent-mode":     {"--agent-mode"},
	} {
		t.Run(name, func(t *testing.T) {
			noticeEnv(t, "")
			got, runs := finishWithUpdateAvailable(t, executedCommand(t, args...))
			if strings.Contains(got, "Update now?") || !strings.Contains(got, "Update with: npm install -g @voiceflow/cli@0.368.0") {
				t.Fatalf("stderr = %q", got)
			}
			if len(runs) != 0 {
				t.Fatalf("ran %q", runs)
			}
		})
	}
}

func TestFinishRunsNothingInCI(t *testing.T) {
	noticeEnv(t, "")
	t.Setenv("CI", "true")
	got, runs := finishWithUpdateAvailable(t, executedCommand(t))
	if strings.Contains(got, "Update now?") || len(runs) != 0 {
		t.Fatalf("stderr %q, ran %q", got, runs)
	}
}

func TestFinishSaysNothingOnADryRun(t *testing.T) {
	noticeEnv(t, "")
	if got, runs := finishWithUpdateAvailable(t, executedCommand(t, "--dry-run")); got != "" || len(runs) != 0 {
		t.Fatalf("stderr %q, ran %q", got, runs)
	}
}

func TestFinishSkipsCommandsThatStayQuiet(t *testing.T) {
	noticeEnv(t, "")
	root := realRoot(t)
	root.InitDefaultCompletionCmd()
	for _, args := range [][]string{{"update"}, {"completion", "bash"}} {
		cmd, _, err := root.Find(args)
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := finishWithUpdateAvailable(t, cmd); got != "" {
			t.Errorf("%v: stderr = %q", args, got)
		}
	}
}
