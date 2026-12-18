package cli

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// Speakeasy names a group with no description "Operations for <group>". Help
// lists every group by its description, so each one needs a real one: add the
// group's tag to .speakeasy/overlays/help-text.yaml and regenerate. A hand
// edit to the group's root.go conflicts with the next regeneration.
func TestEveryGroupHasADescription(t *testing.T) {
	root, err := NewRootCommand()
	if err != nil {
		t.Fatal(err)
	}
	var check func(c *cobra.Command)
	check = func(c *cobra.Command) {
		for _, child := range c.Commands() {
			if strings.HasPrefix(child.Short, "Operations for ") || strings.HasPrefix(child.Long, "Operations for ") {
				t.Errorf("%q has the generated description %q; describe it in .speakeasy/overlays/help-text.yaml", child.CommandPath(), child.Short)
			}
			check(child)
		}
	}
	check(root)
}
