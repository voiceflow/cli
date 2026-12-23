//go:build !windows

package update

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"testing"
)

// These run sh, never a package manager.

func TestExecRunnerReportsTheExitStatus(t *testing.T) {
	err := ExecRunner{}.Run(context.Background(), "sh", "-c", "exit 3")
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 3 {
		t.Fatalf("Run error = %v, want exit status 3", err)
	}
}

func TestExecRunnerSurvivesCtrlCAndWaitsForTheChild(t *testing.T) {
	// The terminal sends Ctrl-C to vf and the package manager alike; this
	// child sends it to vf, here the test binary, which would die of it if
	// Run did not catch it, then finishes on its own.
	err := ExecRunner{}.Run(context.Background(), "sh", "-c", "kill -INT $PPID; sleep 0.2; exit 0")
	if err != nil {
		t.Fatalf("Run error = %v", err)
	}
}

func TestExecRunnerQueriesRunWithoutVfsUpdateCheck(t *testing.T) {
	out, err := ExecRunner{}.Output(context.Background(), "sh", "-c", "echo \"check=$VF_NO_UPDATE_CHECK\"; echo noise >&2")
	if err != nil || strings.TrimSpace(out) != "check=1" {
		t.Fatalf("Output = %q, %v; want only stdout, with the check off", out, err)
	}
}
