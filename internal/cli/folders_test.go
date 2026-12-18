package cli

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/voiceflow/cli/internal/output"
)

const (
	// folderedDocs are three documents: one in a nested folder, one at the
	// top level, and one in a folder the folder list doesn't have.
	folderedDocs = `{"documents":[` +
		`{"id":"6b0e171cef80cdc9a190df12","data":{"type":"md","name":"billing.md","canEdit":true},"status":{"type":"SUCCESS"},"smartChunking":null,"folderID":"6b0e17a9297e8fc83d56fdec"},` +
		`{"id":"6b0e1751531cd7f76532bc3a","data":{"type":"table","name":"Plans","canEdit":true},"status":{"type":"SUCCESS"},"smartChunking":null,"folderID":null},` +
		`{"id":"6b0e17520000000000000003","data":{"type":"md","name":"refunds.md","canEdit":true},"status":{"type":"PENDING"},"smartChunking":null,"folderID":"6b0e17a90000000000000999"}]}`
	folders = `{"folders":[` +
		`{"id":"6b0e17a9297e8fc83d56fdec","name":"Billing","parentID":"6b0e17a90000000000000001","createdAt":"2026-11-01T00:00:00Z","updatedAt":"2026-11-01T00:00:00Z"},` +
		`{"id":"6b0e17a90000000000000001","name":"FAQ","parentID":null,"createdAt":"2026-11-01T00:00:00Z","updatedAt":"2026-11-01T00:00:00Z"}]}`
)

// `document list -o table` names each document's folder: a document carries
// only its folder's 24-character ID, which nobody could match to a folder
// but by eye. Every other format prints the API's answer as it came, and
// reads no folders.
func TestTheDocumentTableNamesEachFolder(t *testing.T) {
	routes := map[string]string{"/v1/stable/document": folderedDocs, "/v1/stable/document-folder": folders}
	list := []string{"document", "list", "-p", "p1", "-e", "main"}

	for _, agent := range []bool{false, true} {
		url, seen := bodyServer(t, routes)
		out, err := runMode(t, url, agent, append(list, "-o", "table")...)
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		lines := strings.Split(out, "\n")
		if !strings.HasSuffix(strings.TrimSpace(lines[0]), "FOLDER") || strings.Contains(out, "FOLDER ID") {
			t.Errorf("the header isn't ... FOLDER:\n%s", out)
		}
		for _, want := range []string{"billing.md", "FAQ/Billing"} {
			if !strings.Contains(lines[1], want) {
				t.Errorf("row 1 doesn't say %q:\n%s", want, out)
			}
		}
		if strings.Contains(lines[2], "6b0e17a9") {
			t.Errorf("a document at the top level has a folder:\n%s", out)
		}
		if !strings.Contains(lines[3], "6b0e17a90000000000000999") {
			t.Errorf("a folder vf can't name doesn't keep its ID:\n%s", out)
		}
		if len(seen()) != 2 {
			t.Errorf("requests = %v, want the documents and the folders", seen())
		}
	}

	for _, format := range []string{"json", "yaml", "pretty"} {
		url, seen := bodyServer(t, routes)
		out, err := runMode(t, url, false, append(list, "-o", format)...)
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		if len(seen()) != 1 || strings.Contains(out, "FAQ/Billing") || !strings.Contains(out, "6b0e17a9297e8fc83d56fdec") {
			t.Errorf("-o %s: %d requests, and printed:\n%s", format, len(seen()), out)
		}
	}

	t.Run("a folder list vf can't read keeps the IDs", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if strings.HasSuffix(r.URL.Path, "/document-folder") {
				w.WriteHeader(http.StatusForbidden)
				w.Write([]byte(`{"message":"Forbidden"}`))
				return
			}
			w.Write([]byte(folderedDocs))
		}))
		t.Cleanup(srv.Close)
		out, err := runMode(t, srv.URL, false, append(list, "-o", "table")...)
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		if !strings.Contains(out, "FOLDER ID") || !strings.Contains(out, "6b0e17a9297e8fc83d56fdec") {
			t.Errorf("didn't keep the IDs:\n%s", out)
		}
	})
}

// At a terminal the table is `document list`'s default view, and it names
// the folders as -o table does.
func TestTheDefaultDocumentTableNamesEachFolder(t *testing.T) {
	saved := output.TableAtATerminal
	output.TableAtATerminal = func(cmd *cobra.Command) bool {
		return cmd.CommandPath() == "vf document list" && output.ForAPerson(cmd)
	}
	t.Cleanup(func() { output.TableAtATerminal = saved })
	url, seen := bodyServer(t, map[string]string{"/v1/stable/document": folderedDocs, "/v1/stable/document-folder": folders})
	out, err := runMode(t, url, false, "document", "list", "-p", "p1", "-e", "main")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "FAQ/Billing") || strings.Contains(out, "FOLDER ID") || len(seen()) != 2 {
		t.Errorf("%d requests, and printed:\n%s", len(seen()), out)
	}
}

// After `document folder create`, Next says how to move a document into the
// new folder; the only Next line was "list them".
func TestAFolderCreateSaysHowToFillIt(t *testing.T) {
	create := find(t, testRoot(t), "document", "folder", "create")
	steps := create.Annotations[output.NextSteps]
	for _, want := range []string{"vf document update --document-id <document id> --folder-id {id}\t", "vf document list -o table\t"} {
		if !strings.Contains(steps, want) {
			t.Errorf("Next doesn't say %q:\n%s", want, steps)
		}
	}
}
