package vcssync

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The golden files were written by the Node scripts 'vf sync' replaces; see
// testdata/README.md. A repository synced by either must show no diff.

func TestWriteExportMatchesTheNodeScript(t *testing.T) {
	out := exportFixture(t, t.TempDir())
	assertSameTree(t, filepath.Join("testdata", "export", "expected"), out)
}

func TestReadDocumentsOfAnExportMatchesTheNodeScript(t *testing.T) {
	repo := newGitRepo(t)
	exportFixture(t, filepath.Join(repo, "voiceflow"))

	documents, err := ReadDocuments(filepath.Join(repo, "voiceflow"), nil)
	if err != nil {
		t.Fatal(err)
	}
	got := StringifyJSON(DocumentsBody(documents, "VFA apply main abc1234"), "  ") + "\n"
	assertGolden(t, filepath.Join("testdata", "documents", "export.expected.json"), got)
}

func TestReadDocumentsOfEdgeCasesMatchesTheNodeScript(t *testing.T) {
	repo := newGitRepo(t)
	copyTree(t, filepath.Join("testdata", "documents", "edge"), filepath.Join(repo, "edge"))
	ignored, err := os.ReadFile(filepath.Join(repo, "edge", ".vfa", "ignored.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(repo, "edge", "ignored.yaml"), string(ignored))
	writeTestFile(t, filepath.Join(repo, ".gitignore"), "edge/ignored.yaml\n")
	git(t, repo, "add", "-A")
	git(t, repo, "commit", "-qm", "fixture")
	untracked, err := os.ReadFile(filepath.Join("testdata", "documents", "untracked.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(repo, "edge", "untracked.yaml"), string(untracked))

	head := "HEAD"
	for name, ref := range map[string]*string{"worktree": nil, "head": &head} {
		t.Run(name, func(t *testing.T) {
			documents, err := ReadDocuments(filepath.Join(repo, "edge"), ref)
			if err != nil {
				t.Fatal(err)
			}
			got := StringifyJSON(DocumentsBody(documents, ""), "  ") + "\n"
			assertGolden(t, filepath.Join("testdata", "documents", "edge."+name+".expected.json"), got)
		})
	}
}

// exportFixture writes the fixture export response under out.
func exportFixture(t *testing.T, out string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "export", "response.json"))
	if err != nil {
		t.Fatal(err)
	}
	response, err := ParseJSON(data)
	if err != nil {
		t.Fatal(err)
	}
	documents, err := ExportDocuments(response)
	if err != nil {
		t.Fatal(err)
	}
	if err := WriteExport(documents, out); err != nil {
		t.Fatal(err)
	}
	return out
}

func newGitRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	repo := t.TempDir()
	git(t, repo, "init", "-q", ".")
	return repo
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=vf", "-c", "user.email=vf@example.com", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func copyTree(t *testing.T, from, to string) {
	t.Helper()
	for path, content := range readTree(t, from) {
		writeTestFile(t, filepath.Join(to, filepath.FromSlash(path)), content)
	}
}

// readTree returns every file under root by its slash-separated path.
func readTree(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(root, path)
		files[filepath.ToSlash(relative)] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func assertSameTree(t *testing.T, want, got string) {
	t.Helper()
	wantFiles, gotFiles := readTree(t, want), readTree(t, got)
	for path, content := range wantFiles {
		if gotContent, ok := gotFiles[path]; !ok {
			t.Errorf("%s was not written", path)
		} else if gotContent != content {
			t.Errorf("%s differs from the Node script's\n--- want\n%s\n--- got\n%s", path, content, gotContent)
		}
	}
	for path := range gotFiles {
		if _, ok := wantFiles[path]; !ok {
			t.Errorf("%s was written, but the Node script writes no such file", path)
		}
	}
}

func assertGolden(t *testing.T, path, got string) {
	t.Helper()
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("output differs from %s\n--- want\n%s\n--- got\n%s", path, want, got)
	}
}
