## vf sync export

Write the environment's draft as VFA files

### Synopsis

Export the environment's draft as VFA YAML, with function code, prompt text,
and playbook and agent instructions in sidecar files.

The server stores the export's key-to-ID lock for the environment, which the
next apply diffs against. Files the export does not name are left in place.

```
vf sync export [flags]
```

### Examples

```
  vf sync export
  vf sync export --project-id <id> --environment-alias staging --out ./voiceflow
```

### Options

```
      --environment-alias string   Environment ID or alias (default: <alias> on branch voiceflow/<alias>, otherwise main)
  -h, --help                       help for export
      --out string                 Directory to write, created if missing (default "./voiceflow")
      --project-id string          Project ID (default: spec.projectID in voiceflow.yaml)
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
