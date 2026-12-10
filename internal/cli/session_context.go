package cli

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"sync"

	"github.com/spf13/cobra"
)

// SessionContext belongs to one interactive vf process, never the host's config.
type SessionContext struct {
	WorkspaceID      string `json:"workspaceID,omitempty"`
	ProjectID        string `json:"projectID,omitempty"`
	EnvironmentAlias string `json:"environmentAlias,omitempty"`
}

var contextID = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$`)

func (c SessionContext) valid() bool {
	for _, id := range []string{c.WorkspaceID, c.ProjectID, c.EnvironmentAlias} {
		if id != "" && !contextID.MatchString(id) {
			return false
		}
	}
	return (c.ProjectID == "" || c.WorkspaceID != "") && (c.EnvironmentAlias == "" || c.ProjectID != "")
}

type sessionContext struct {
	mu     sync.Mutex
	value  SessionContext
	out    io.Writer
	marked bool
}

func (s *sessionContext) get() SessionContext { s.mu.Lock(); defer s.mu.Unlock(); return s.value }
func (s *sessionContext) set(value SessionContext) error {
	if !value.valid() {
		return fmt.Errorf("choose a workspace before an agent, and an agent before an environment; IDs must be valid")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.value = value
	if s.marked {
		data, _ := json.Marshal(value)
		_, err := fmt.Fprintf(s.out, "\x1b]1337;vf-context;%s\x07", base64.StdEncoding.EncodeToString(data))
		return err
	}
	return nil
}
func (s *sessionContext) control(raw json.RawMessage) error {
	var value SessionContext
	if err := json.Unmarshal(raw, &value); err != nil {
		return err
	}
	return s.set(value)
}
func addSessionContext(root *cobra.Command, s *sessionContext) {
	if s == nil {
		return
	}
	context := &cobra.Command{Use: "context", Short: "Choose this shell's workspace, agent and environment"}
	show := func(cmd *cobra.Command, _ []string) error { return json.NewEncoder(cmd.OutOrStdout()).Encode(s.get()) }
	context.RunE = show
	context.AddCommand(&cobra.Command{Use: "show", Short: "Show this shell's context", Args: cobra.NoArgs, RunE: show})
	context.AddCommand(&cobra.Command{Use: "clear", Short: "Clear this shell's context", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		if err := s.set(SessionContext{}); err != nil {
			return err
		}
		return show(cmd, nil)
	}})
	var workspace, project, environment string
	use := &cobra.Command{Use: "use", Short: "Set defaults for subsequent commands in this shell", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		next := s.get()
		if cmd.Flags().Changed("workspace-id") {
			if next.WorkspaceID != workspace {
				next.ProjectID = ""
				next.EnvironmentAlias = ""
			}
			next.WorkspaceID = workspace
		}
		if cmd.Flags().Changed("project-id") {
			if next.ProjectID != project {
				next.EnvironmentAlias = ""
			}
			next.ProjectID = project
		}
		if cmd.Flags().Changed("environment-alias") {
			next.EnvironmentAlias = environment
		}
		if err := s.set(next); err != nil {
			return err
		}
		return show(cmd, nil)
	}}
	use.Flags().StringVar(&workspace, "workspace-id", "", "Workspace ID")
	use.Flags().StringVarP(&project, "project-id", "p", "", "Agent/project ID")
	use.Flags().StringVarP(&environment, "environment-alias", "e", "", "Environment alias")
	context.AddCommand(use)
	root.AddCommand(context)
}

// Set supported command flags before parsing the explicit arguments. Parsing
// then overrides these defaults, including aliases; no command text is rewritten.
func applySessionContext(root *cobra.Command, args []string, s *sessionContext) {
	if s == nil {
		return
	}
	cmd, _, err := root.Find(args)
	if err != nil || cmd.Name() == "context" || cmd.Parent() != nil && cmd.Parent().Name() == "context" {
		return
	}
	value := s.get()
	for name, id := range map[string]string{"workspace-id": value.WorkspaceID, "project-id": value.ProjectID, "environment-alias": value.EnvironmentAlias} {
		if id != "" && cmd.Flags().Lookup(name) != nil {
			_ = cmd.Flags().Set(name, id)
		}
	}
}
