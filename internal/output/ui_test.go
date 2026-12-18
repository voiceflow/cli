package output

import (
	"bytes"
	"os"
	"testing"

	"github.com/spf13/cobra"
)

// unsetenv removes name for the duration of the test. t.Setenv can only set,
// and an exported NO_COLOR or FORCE_COLOR on the host would decide the result.
func unsetenv(t *testing.T, name string) {
	t.Helper()
	if old, ok := os.LookupEnv(name); ok {
		t.Cleanup(func() { _ = os.Setenv(name, old) })
	}
	_ = os.Unsetenv(name)
}

func uiFor(t *testing.T, colorFlag string, agent bool) (color, decorate bool) {
	t.Helper()
	ResetAgentMode()
	t.Cleanup(ResetAgentMode)
	if agent {
		t.Setenv("FORCE_AGENT_MODE", "1")
		InitAgentMode(&cobra.Command{Use: "vf"})
	}
	cmd := &cobra.Command{Use: "vf"}
	cmd.Flags().String("color", "auto", "")
	if err := cmd.Flags().Set("color", colorFlag); err != nil {
		t.Fatal(err)
	}
	u := UI(cmd, &bytes.Buffer{})
	return u.Colored(), u.Decorated()
}

func TestUIIsPlainForAPipe(t *testing.T) {
	unsetenv(t, "NO_COLOR")
	unsetenv(t, "FORCE_COLOR")
	if color, decorate := uiFor(t, "auto", false); color || decorate {
		t.Fatalf("color=%v decorate=%v for a non-terminal, want neither", color, decorate)
	}
}

func TestUIColorsAPipeOnlyWhenAsked(t *testing.T) {
	unsetenv(t, "NO_COLOR")
	unsetenv(t, "FORCE_COLOR")
	if color, decorate := uiFor(t, "always", false); !color || decorate {
		t.Fatalf("--color=always: color=%v decorate=%v, want color without decoration", color, decorate)
	}

	t.Setenv("FORCE_COLOR", "1")
	if color, decorate := uiFor(t, "auto", false); !color || decorate {
		t.Fatalf("FORCE_COLOR: color=%v decorate=%v, want color without decoration", color, decorate)
	}
}

func TestUIHonorsNoColorAndNever(t *testing.T) {
	t.Setenv("FORCE_COLOR", "1")
	if color, _ := uiFor(t, "never", false); color {
		t.Fatal("--color=never still colored")
	}

	unsetenv(t, "FORCE_COLOR")
	t.Setenv("NO_COLOR", "1")
	if color, _ := uiFor(t, "auto", false); color {
		t.Fatal("NO_COLOR still colored")
	}
}

func TestUIIsPlainInAgentModeWhateverTheFlags(t *testing.T) {
	t.Setenv("FORCE_COLOR", "1")
	if color, decorate := uiFor(t, "always", true); color || decorate {
		t.Fatalf("agent mode: color=%v decorate=%v, want neither", color, decorate)
	}
}

func TestUIIsPlainOnStdoutForMachineOutput(t *testing.T) {
	unsetenv(t, "NO_COLOR")
	unsetenv(t, "FORCE_COLOR")
	ResetAgentMode()
	t.Cleanup(ResetAgentMode)
	for _, args := range [][]string{
		{"--output-format", "json"},
		{"--output-format", "yaml"},
		{"--output-format", "toon"},
		{"--jq", ".name"},
		{"--color", "always", "--output-format", "json"},
	} {
		cmd := &cobra.Command{Use: "vf"}
		cmd.Flags().String("color", "auto", "")
		cmd.Flags().String("output-format", "pretty", "")
		cmd.Flags().String("jq", "", "")
		if err := cmd.ParseFlags(args); err != nil {
			t.Fatal(err)
		}
		stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
		cmd.SetOut(stdout)
		cmd.SetErr(stderr)

		if o := uiOptions(cmd, stdout, true); o.Color || o.Decorate {
			t.Errorf("%v: stdout at a terminal got color=%v decorate=%v, want neither", args, o.Color, o.Decorate)
		}
		// An error printed on stderr is for the person, whatever stdout carries.
		if o := uiOptions(cmd, stderr, true); !o.Color || !o.Decorate {
			t.Errorf("%v: stderr at a terminal got color=%v decorate=%v, want both", args, o.Color, o.Decorate)
		}
	}
}

func TestUIDecoratesStdoutForPeople(t *testing.T) {
	unsetenv(t, "NO_COLOR")
	unsetenv(t, "FORCE_COLOR")
	ResetAgentMode()
	t.Cleanup(ResetAgentMode)
	for _, format := range []string{"pretty", "table"} {
		cmd := &cobra.Command{Use: "vf"}
		cmd.Flags().String("color", "auto", "")
		cmd.Flags().String("output-format", "pretty", "")
		cmd.Flags().String("jq", "", "")
		if err := cmd.Flags().Set("output-format", format); err != nil {
			t.Fatal(err)
		}
		stdout := &bytes.Buffer{}
		cmd.SetOut(stdout)
		if o := uiOptions(cmd, stdout, true); !o.Color || !o.Decorate {
			t.Errorf("-o %s: color=%v decorate=%v, want both", format, o.Color, o.Decorate)
		}
	}
}

// TERM=dumb turns automatic color off; --color=always and FORCE_COLOR still
// turn it on.
func TestUIHonorsTermDumb(t *testing.T) {
	unsetenv(t, "NO_COLOR")
	unsetenv(t, "FORCE_COLOR")
	t.Setenv("TERM", "dumb")
	if wantsColor("auto", true) {
		t.Error("TERM=dumb at a terminal still colored")
	}
	if !wantsColor("always", true) {
		t.Error("--color=always should still color under TERM=dumb")
	}
	t.Setenv("FORCE_COLOR", "1")
	if !wantsColor("auto", true) {
		t.Error("FORCE_COLOR should still color under TERM=dumb")
	}
}
