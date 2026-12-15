## vf sync apply

Import a VFA folder into the environment and put it live

### Synopsis

Send every document of the input directory to the import route. The server
diffs them against the origin environment through the lock it stores for it,
applies the changes in a working environment, publishes it, merges it back
into the origin and removes it. The merge puts the origin's draft live.

With no stored lock, every resource is deleted and recreated with a new ID.
When nothing differs, no environment is created. On a branch that syncs no
environment, apply does nothing.

Every variable, function, API tool, test, prompt, playbook, agent, agent
behavior and agent routing document is read. Function, prompt, playbook and
agent documents resolve spec.code.file, spec.system.file, spec.prompt.file
and spec.instructions.file relative to the YAML file and inline them. A key
declared twice in one kind is an error. The folder must be in a Git
repository: untracked files are read too, and ignored ones are not.

With --dry-run, apply reads and validates the documents and prints the
request body as JSON without sending it, so it needs no project, token or
synced branch. Without --name it prints only { documents }.

```
vf sync apply [flags]
```

### Examples

```
  vf sync apply --name "Apply main abc1234" --commit "$GITHUB_SHA"
  vf sync apply --in ./voiceflow --project-id <id> --environment-alias staging --name "Hotfix"
  vf sync apply --dry-run --ref HEAD~1 > body.json
```

### Options

```
      --commit string              Git commit to record against the version the import puts live; an environment that already holds it applies nothing
      --environment-alias string   Origin environment ID or alias (default: main on the default branch, <alias> on voiceflow/<alias>; any other branch applies nothing)
  -h, --help                       help for apply
      --in string                  Directory to read (default "./voiceflow")
      --name string                Name of the working environment and its release (required unless --dry-run)
      --project-id string          Project ID (default: spec.projectID in voiceflow.yaml)
      --ref string                 Git ref to read (default: the working tree)
```

### Options inherited from parent commands

```
      --agent-mode             Enable structured errors and default TOON output for AI coding agents. Automatically enabled when a known agent environment is detected (CLAUDE_CODE, CURSOR_AGENT, etc.). Use --agent-mode=false to disable.
      --color string           Control colored output: auto (color when output is a TTY), always, or never. Respects NO_COLOR and FORCE_COLOR env vars. (default "auto")
  -d, --debug                  Log request and response diagnostics to stderr
      --dry-run                Preview the request that would be sent without executing it (output to stderr)
  -H, --header stringArray     Set a custom HTTP request header (format: "Key: Value"). Can be specified multiple times.
      --include-headers        Include HTTP response headers in the output
  -q, --jq string              Filter and transform output using a jq expression (e.g., '.name', '.items[] | .id')
      --no-interactive         Disable all interactive features (auto-prompting, explorer auto-launch, TUI forms)
  -o, --output-format string   Specify the output format. Options: pretty, json, yaml, table, toon. (default "pretty")
      --server-url string      Override the default server URL
      --timeout string         HTTP request timeout (e.g., 30s, 5m, 100ms)
      --token string           Voiceflow bearer token
      --usage                  Print the CLI Usage schema in KDL format
```

### SEE ALSO

* [vf sync](vf_sync.md)	 - Sync an agent environment with VFA files in a Git repository
