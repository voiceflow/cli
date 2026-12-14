## vf sync documents

Print the import request body a VFA folder makes

### Synopsis

Read every variable, function, API tool, test, prompt, playbook, agent, agent
behavior and agent routing document of a VFA folder and print them as JSON.
The output can be sent to the import route, which diffs it against the
environment's stored lock.

Function, prompt, playbook and agent documents resolve spec.code.file,
spec.system.file, spec.prompt.file and spec.instructions.file relative to
the YAML file and inline them. A key declared twice in one kind is an error.
The folder must be in a Git repository: untracked files are read too, and
ignored ones are not.

```
vf sync documents <directory> [flags]
```

### Examples

```
  vf sync documents ./voiceflow
  vf sync documents ./voiceflow --ref HEAD~1 --name "Preview"
```

### Options

```
  -h, --help          help for documents
      --name string   Working environment name; prints the whole request body instead of { documents }
      --ref string    Git ref to read (default: the working tree)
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
