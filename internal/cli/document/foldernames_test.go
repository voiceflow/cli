package document

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/voiceflow/cli/internal/sdk/models/components"
)

func jsonNames(t reflect.Type) []string {
	var names []string
	for i := 0; i < t.NumField(); i++ {
		if name, _, _ := strings.Cut(t.Field(i).Tag.Get("json"), ","); name != "" && name != "-" {
			names = append(names, name)
		}
	}
	return names
}

// The table prints a folderedDocument in place of the API's document, so a
// field the API's document gains must be carried, or the table drops it.
func TestAFolderedDocumentKeepsEveryField(t *testing.T) {
	carried := jsonNames(reflect.TypeOf(folderedDocument{}))
	for _, name := range jsonNames(reflect.TypeOf(components.StableDocument{})) {
		if name != "folderID" && !slices.Contains(carried, name) {
			t.Errorf("folderedDocument doesn't carry %q", name)
		}
	}
}

func TestAFolderIsNamedByItsPath(t *testing.T) {
	id := func(s string) *string { return &s }
	paths := folderPaths([]components.StableDocumentFolder{
		{ID: "f-billing", Name: "Billing", ParentID: id("f-faq")},
		{ID: "f-faq", Name: "FAQ"},
		{ID: "f-orphan", Name: "Orphan", ParentID: id("f-gone")},
		{ID: "f-a", Name: "A", ParentID: id("f-b")},
		{ID: "f-b", Name: "B", ParentID: id("f-a")},
	})
	want := map[string]string{"f-billing": "FAQ/Billing", "f-faq": "FAQ", "f-orphan": "Orphan", "f-a": "B/A", "f-b": "A/B"}
	if !reflect.DeepEqual(paths, want) {
		t.Errorf("paths = %v\nwant %v", paths, want)
	}

	docs := fileUnder([]components.StableDocument{
		{ID: "d1", FolderID: id("f-billing")}, {ID: "d2"}, {ID: "d3", FolderID: id("f-deleted")},
	}, paths)
	var got []string
	for _, d := range docs {
		if d.Folder == nil {
			got = append(got, d.ID+":")
		} else {
			got = append(got, d.ID+":"+*d.Folder)
		}
	}
	if s := strings.Join(got, " "); s != "d1:FAQ/Billing d2: d3:f-deleted" {
		t.Errorf("filed under %s", s)
	}
}
