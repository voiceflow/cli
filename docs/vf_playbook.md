## vf playbook

Build playbooks: instructions, tools and exit paths

### Synopsis

Build playbooks: instructions, tools and exit paths

```
vf playbook [flags]
```

### Options

```
  -h, --help   help for playbook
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

* [vf](vf.md)	 - vf: Build, test, and operate Voiceflow AI agents from your terminal, your CI, or your coding agent
* [vf playbook create](vf_playbook_create.md)	 - Create playbook
* [vf playbook delete](vf_playbook_delete.md)	 - Delete playbook
* [vf playbook get](vf_playbook_get.md)	 - Get playbook
* [vf playbook list](vf_playbook_list.md)	 - List playbooks
* [vf playbook update](vf_playbook_update.md)	 - Update playbook
