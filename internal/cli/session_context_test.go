package cli

import (
	"bytes"
	"github.com/voiceflow/cli/internal/ui"
	"strings"
	"testing"
)

func TestSessionContextDefaultsAndExplicitFlagPrecedence(t *testing.T) {
	s := &sessionContext{value: SessionContext{"w", "p", "main"}}
	root, err := NewRootCommand()
	if err != nil {
		t.Fatal(err)
	}
	args := []string{"agent", "get", "-p", "other", "-e", "staging"}
	applySessionContext(root, args, s)
	cmd, rest, _ := root.Find(args)
	if err := cmd.ParseFlags(rest); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"project-id": "other", "environment-alias": "staging"} {
		got, _ := cmd.Flags().GetString(name)
		if got != want {
			t.Fatalf("%s=%s", name, got)
		}
	}
	if s.get().ProjectID != "p" {
		t.Fatal("an explicit per-command flag changed session defaults")
	}
	root, _ = NewRootCommand()
	applySessionContext(root, []string{"project", "list"}, s)
	cmd, _, _ = root.Find([]string{"project", "list"})
	got, _ := cmd.Flags().GetString("workspace-id")
	if got != "w" || !cmd.Flags().Changed("workspace-id") {
		t.Fatal("context was not supplied to native required flags")
	}
}
func TestSessionContextCommandsAndParentResets(t *testing.T) {
	isolate(t)
	var out bytes.Buffer
	s := &sessionContext{out: &out, marked: true}
	u := ui.New(&out, ui.Options{})
	for _, args := range [][]string{{"context", "use", "--workspace-id", "w", "--project-id", "p", "--environment-alias", "main"}, {"context", "use", "--project-id", "other"}} {
		runLineContextTo(u, args, &out, &out, s)
	}
	if got := s.get(); got.WorkspaceID != "w" || got.ProjectID != "other" || got.EnvironmentAlias != "" {
		t.Fatal(got)
	}
	if !strings.Contains(out.String(), "\x1b]1337;vf-context;") {
		t.Fatal("context changes were not emitted structurally")
	}
	runLineContextTo(u, []string{"context", "use", "--workspace-id", "next"}, &out, &out, s)
	if s.get().ProjectID != "" {
		t.Fatal("workspace change retained the prior agent")
	}
	runLineContextTo(u, []string{"context", "clear"}, &out, &out, s)
	if s.get() != (SessionContext{}) {
		t.Fatal("clear retained scope")
	}
	for _, c := range []SessionContext{{ProjectID: "p"}, {WorkspaceID: "w", EnvironmentAlias: "e"}, {WorkspaceID: "bad\nID"}} {
		if err := s.set(c); err == nil {
			t.Fatal("invalid context accepted", c)
		}
	}
}
