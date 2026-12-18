package output

import (
	"strings"
	"testing"
)

// A create's own next steps come first, with what it made and the scope
// flags filled in, then the "see it" and "list them" every create gets.
func TestACreateNamesItsOwnNextSteps(t *testing.T) {
	cmd := scopedCmd(t, "folder", "create", map[string]string{"project-id": "p1", "environment-alias": "main"})
	cmd.Annotations = map[string]string{NextSteps: "vf folder list --folder-id {id}\tits contents\nnot a step"}
	var got []string
	for _, tip := range nextSteps(cmd, "folder", "f1", nil) {
		got = append(got, tip.Command+"  "+tip.Does)
	}
	want := []string{
		"vf folder list --folder-id f1 --project-id p1 --environment-alias main  its contents",
		"vf folder get --project-id p1 --environment-alias main --folder-id f1  see it",
		"vf folder list --project-id p1 --environment-alias main  list them",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("tips =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
