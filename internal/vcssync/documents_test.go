package vcssync

import (
	"math"
	"path/filepath"
	"testing"
)

// Each message is the one the Node vfa:documents script prints for the same
// folder.
func TestReadDocumentsFailsAsTheNodeScriptDoes(t *testing.T) {
	for name, tc := range map[string]struct {
		files map[string]string
		want  string
	}{
		"unknown variable field": {
			files: map[string]string{"doc.yaml": `{version: vfa/v1, kind: VariableList, metadata: {key: v}, spec: {a: {color: c, colour: d, size: 1}}}`},
			want:  "f/doc.yaml (working tree) variable a: unknown field colour, size",
		},
		"variable declared twice": {
			files: map[string]string{"doc.yaml": "{version: vfa/v1, kind: VariableList, metadata: {key: v}, spec: {a: {color: c}}}\n---\n{version: vfa/v1, kind: VariableList, metadata: {key: v}, spec: {a: {color: d}}}"},
			want:  "f/doc.yaml (working tree) variable a: also declared in f/doc.yaml",
		},
		"function declared twice": {
			files: map[string]string{
				"code.js": "x",
				"a.yaml":  "version: vfa/v1\nkind: Function\nmetadata: {key: f}\nspec: {code: {file: code.js}}\n",
				"b.yaml":  "version: vfa/v1\nkind: Function\nmetadata: {key: f}\nspec: {code: {file: code.js}}\n",
			},
			want: "f/b.yaml (working tree) function f: also declared in f/a.yaml",
		},
		"missing sidecar": {
			files: map[string]string{"doc.yaml": `{version: vfa/v1, kind: Prompt, metadata: {key: p}, spec: {system: {file: missing.md}}}`},
			want:  "f/doc.yaml (working tree) prompt p: system file f/missing.md not found",
		},
		"sidecar outside the folder": {
			files: map[string]string{"doc.yaml": `{version: vfa/v1, kind: Prompt, metadata: {key: p}, spec: {system: {file: ../../etc/passwd}}}`},
			want:  "f/doc.yaml (working tree) prompt p: system.file must stay inside the VFA folder",
		},
		"inline sidecar": {
			files: map[string]string{"doc.yaml": `{version: vfa/v1, kind: Agent, metadata: {key: agent}, spec: {prompt: "inline"}}`},
			want:  "f/doc.yaml (working tree) agent agent: prompt.file must name a sidecar",
		},
		"upper-case HTTP method": {
			files: map[string]string{"doc.yaml": `{version: vfa/v1, kind: ApiTool, metadata: {key: t}, spec: {httpMethod: GET}}`},
			want:  "f/doc.yaml (working tree) API tool t: httpMethod must be get, put, post, patch or delete",
		},
		"unsupported body": {
			files: map[string]string{"doc.yaml": `{version: vfa/v1, kind: ApiTool, metadata: {key: t}, spec: {httpMethod: get, body: {type: graphql}}}`},
			want:  "f/doc.yaml (working tree) API tool t: unsupported body type graphql",
		},
		"header without key": {
			files: map[string]string{"doc.yaml": `{version: vfa/v1, kind: ApiTool, metadata: {key: t}, spec: {httpMethod: get, headers: [{value: 1}]}}`},
			want:  "f/doc.yaml (working tree) API tool t: invalid headers[0]",
		},
		"turns not a list": {
			files: map[string]string{"doc.yaml": `{version: vfa/v1, kind: Test, metadata: {key: t}, spec: {turns: {}}}`},
			want:  "f/doc.yaml (working tree) test t: turns must be a list",
		},
		"unknown turn type": {
			files: map[string]string{"doc.yaml": `{version: vfa/v1, kind: Test, metadata: {key: t}, spec: {turns: [{type: user}, {type: bot}]}}`},
			want:  "f/doc.yaml (working tree) test t: invalid turns[1].type",
		},
		"agent turn without checks": {
			files: map[string]string{"doc.yaml": `{version: vfa/v1, kind: Test, metadata: {key: t}, spec: {turns: [{type: agent}]}}`},
			want:  "f/doc.yaml (working tree) test t: turns[0].checks must be a list",
		},
		"route without playbook": {
			files: map[string]string{"doc.yaml": `{version: vfa/v1, kind: AgentRouting, metadata: {key: agent}, spec: {playbooks: [{}]}}`},
			want:  "f/doc.yaml (working tree) agent routing agent: playbooks[0].playbook must name a Playbook key",
		},
		"missing key": {
			files: map[string]string{"doc.yaml": `{version: vfa/v1, kind: Function, metadata: {}, spec: {}}`},
			want:  "f/doc.yaml: Function metadata.key is required",
		},
		"path without name": {
			files: map[string]string{"doc.yaml": `{version: vfa/v1, kind: Function, metadata: {key: f}, spec: {code: {file: doc.yaml}, paths: [{label: x}]}}`},
			want:  "f/doc.yaml (working tree) function f: invalid paths[0]",
		},
		"input with unknown field": {
			files: map[string]string{"doc.yaml": `{version: vfa/v1, kind: Function, metadata: {key: f}, spec: {code: {file: doc.yaml}, inputs: {a: {type: string}}}}`},
			want:  "f/doc.yaml (working tree) function f: inputs.a has unknown field type",
		},
		"playbook without spec": {
			files: map[string]string{"doc.yaml": `{version: vfa/v1, kind: Playbook, metadata: {key: p}}`},
			want:  "Cannot read properties of undefined (reading 'name')",
		},
		"playbook with null spec": {
			files: map[string]string{"doc.yaml": `{version: vfa/v1, kind: Playbook, metadata: {key: p}, spec: null}`},
			want:  "Cannot read properties of null (reading 'name')",
		},
	} {
		t.Run(name, func(t *testing.T) {
			repo := newGitRepo(t)
			for path, content := range tc.files {
				writeTestFile(t, filepath.Join(repo, "f", path), content)
			}
			documents, err := ReadDocuments(filepath.Join(repo, "f"), nil)
			if err == nil {
				t.Fatalf("read %d documents, want error %q", len(documents), tc.want)
			}
			if err.Error() != tc.want {
				t.Fatalf("error = %q\nwant    %q", err, tc.want)
			}
		})
	}
}

func TestReadDocumentsOutsideAGitRepositoryFails(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
	if _, err := ReadDocuments(dir, nil); err == nil {
		t.Fatal("read documents outside a Git repository")
	}
}

func TestParseYAMLDocumentsResolvesTheCoreSchema(t *testing.T) {
	documents, err := ParseYAMLDocuments("a: yes\nb: 012\nc: 0o12\nd: 0x1F\ne: ~\nf: .NaN\ng: -.inf\nh: '1'\ni: !!str 2\nj: 1e3\nk: True\n<<: {x: 1}\n---\n- 1\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(documents) != 2 {
		t.Fatalf("parsed %d documents, want 2", len(documents))
	}
	m := documents[0].(*Map)
	for key, want := range map[string]any{"a": "yes", "b": 12.0, "c": 10.0, "d": 31.0, "e": nil, "g": math.Inf(-1), "h": "1", "i": "2", "j": 1000.0, "k": true} {
		if got, _ := m.Get(key); got != want {
			t.Errorf("%s = %#v, want %#v", key, got, want)
		}
	}
	if f, _ := m.Get("f"); !math.IsNaN(f.(float64)) {
		t.Errorf("f = %v, want NaN", f)
	}
	if _, ok := m.Get("<<"); !ok {
		t.Error("<< should be an ordinary key, as YAML 1.2 has no merge keys")
	}
	if _, err := ParseYAMLDocuments("a: 1\na: 2\n"); err == nil {
		t.Error("a duplicate key parsed")
	}
}

func TestKindCountsKeepsFirstAppearanceOrder(t *testing.T) {
	documents := []any{
		NewMap().Set("kind", "Function"),
		NewMap().Set("kind", "Test"),
		NewMap().Set("kind", "Function"),
	}
	if got := KindCounts(documents); got != "2 Function, 1 Test" {
		t.Fatalf("KindCounts = %q", got)
	}
}

func TestSafeRelativePathRefusesEscapes(t *testing.T) {
	for value, want := range map[any]string{
		"/etc/passwd":    "invalid export path: /etc/passwd",
		"":               "invalid export path: ",
		"../x.yaml":      "export path escapes target directory: ../x.yaml",
		"a/../../x.yaml": "export path escapes target directory: a/../../x.yaml",
		jsUndefined{}:    "invalid export path: undefined",
	} {
		if _, err := safeRelativePath(value); err == nil || err.Error() != want {
			t.Errorf("safeRelativePath(%v) error = %v, want %q", value, err, want)
		}
	}
	if got, err := safeRelativePath("./a/./b.yaml"); err != nil || got != "a/b.yaml" {
		t.Errorf("safeRelativePath = %q, %v", got, err)
	}
}
