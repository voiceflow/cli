package cli

import (
	"os"
	"path/filepath"
	"testing"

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

	previousTerminal, previousDetect := isTerminal, detectInstall
	t.Cleanup(func() { isTerminal, detectInstall = previousTerminal, previousDetect })
	isTerminal = func(*os.File) bool { return true }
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

func TestUpdateCheckIsOff(t *testing.T) {
	for name, tc := range map[string]struct {
		config string
		env    map[string]string
		args   []string
		dev    bool
	}{
		"VF_NO_UPDATE_CHECK":  {env: map[string]string{"VF_NO_UPDATE_CHECK": "true"}},
		"update.check: false": {config: "update:\n  check: false\n"},
		"a development build": {dev: true},
		"vf update":           {args: []string{"update", "--check"}},
		"vf completion":       {args: []string{"completion", "zsh"}},
		"shell completion":    {args: []string{"__complete", "pro"}},
	} {
		t.Run(name, func(t *testing.T) {
			noticeEnv(t, tc.config)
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
			if notifier := startUpdateNotice(args); notifier != nil {
				t.Fatal("the update check started")
			}
		})
	}
}

func TestUpdateCheckStartsForAnOrdinaryCommand(t *testing.T) {
	noticeEnv(t, "")
	// Point the lookup at nothing, so the test never reaches the network.
	previousChecker := newUpdateChecker
	t.Cleanup(func() { newUpdateChecker = previousChecker })
	newUpdateChecker = func() *update.Checker {
		checker := update.NewChecker()
		checker.GitHubURL = "http://127.0.0.1:1/unreachable"
		return checker
	}
	if notifier := startUpdateNotice([]string{"project", "list"}); notifier == nil {
		t.Fatal("the update check did not start")
	}
}

func TestFinishSkipsCommandsThatStayQuiet(t *testing.T) {
	noticeEnv(t, "")
	// A nil notifier and a quiet command both return before touching it.
	finishUpdateNotice(nil, commandWith(t), nil)
	finishUpdateNotice(&update.Notifier{}, &cobra.Command{Use: "update"}, nil)
	finishUpdateNotice(&update.Notifier{}, &cobra.Command{Use: "__complete"}, nil)
}
