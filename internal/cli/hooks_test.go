package cli

import (
	"testing"

	"github.com/spf13/cobra"
)

func TestFindCommandMatchesThePathExactly(t *testing.T) {
	root, err := NewRootCommand()
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		"":                "vf",
		"analytics query": "vf analytics query",
		"workspace list":  "vf workspace list",
	} {
		cmd, err := findCommand(root, path)
		if err != nil {
			t.Errorf("%q: %v", path, err)
			continue
		}
		if cmd.CommandPath() != want {
			t.Errorf("%q found %q, want %q", path, cmd.CommandPath(), want)
		}
	}
	// cobra's Find would return vf analytics for both of these.
	for _, path := range []string{"analytics nope", "analytics query nope"} {
		if cmd, err := findCommand(root, path); err == nil {
			t.Errorf("%q found %q, want an error", path, cmd.CommandPath())
		}
	}
}

// Every hook has to find its command, or NewRootCommand fails; this names the
// hook that didn't.
func TestEveryCommandHookFindsItsCommand(t *testing.T) {
	root, err := NewRootCommand()
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range commandHooks {
		if _, err := findCommand(root, h.path); err != nil {
			t.Error(err)
		}
	}
}

func TestApplyCommandHooksFailsOnAMissingCommand(t *testing.T) {
	saved := commandHooks
	t.Cleanup(func() { commandHooks = saved })
	commandHooks = []commandHook{{"no-such-group", func(*cobra.Command) {}}}
	if _, err := NewRootCommand(); err == nil {
		t.Fatal("NewRootCommand succeeded with a hook on a missing command")
	}
}
