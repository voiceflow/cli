## vf sync

Sync an agent environment with VFA files in a Git repository

### Synopsis

Sync an agent environment with VFA files in a Git repository.

A connected repository holds the environment as VFA (vfa/v1) YAML documents,
with function code, prompt text and instructions in sidecar files beside
them. The server stores a lock for each environment that maps document keys
to resource IDs, so an import changes only what differs.

The main environment syncs to the default branch and every other
environment to voiceflow/<alias>. Without --environment-alias the commands
pick the environment from the branch (GITHUB_REF_NAME in GitHub Actions,
VFA_DEFAULT_BRANCH naming the default branch).

Authentication: --token or VF_TOKEN, such as the Voiceflow API key the
repository's VF_TOKEN secret holds; otherwise the 'vf auth login' session.
Server: --server-url or VF_SERVER_URL, then VFA_API_URL, then spec.api.url
in voiceflow.yaml. Without --project-id the project is spec.projectID in
voiceflow.yaml. VF_TOKEN, VFA_API_URL, GITHUB_REF_NAME and
VFA_DEFAULT_BRANCH are also read from .env.local in the working directory;
variables already set win.

Subcommands:
  export     - Write the environment's draft as VFA files
  documents  - Print the import request body a VFA folder makes
  apply      - Import a VFA folder into the environment and put it live

### Options

```
  -h, --help   help for sync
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

* [vf](vf.md)	 - Realtime: Realtime gateway API service
* [vf sync apply](vf_sync_apply.md)	 - Import a VFA folder into the environment and put it live
* [vf sync documents](vf_sync_documents.md)	 - Print the import request body a VFA folder makes
* [vf sync export](vf_sync_export.md)	 - Write the environment's draft as VFA files
