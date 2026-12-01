## vf session update

Set variables in the session

### Synopsis

Set variables in the current session, keeping the others. The agent reads them from its next turn.

```
vf session update [flags]
```

### Examples

```
  vf session update -p <id> -e <alias> --var tier=gold
```

### Options

```
  -e, --environment-alias string   The environment's alias, such as main or dev; 'vf environment list' lists them. [required]
  -h, --help                       help for update
  -p, --project-id string          The project's ID: in Creator, under the agent's Settings → General, or from 'vf project list'. [required]
  -s, --session string             The session to act on. Without it, the current one: the one the last 'vf session start' began.
      --var stringArray            A variable to set, as name=value; repeat it for more. The value is text, unless it is a JSON number, true, false or null.
      --variables string           Variables to set, as a JSON object keyed by name, such as {"tier":"gold","visits":3}. --var sets one on top. @file reads the text from a file, and - from stdin.
```

### Options inherited from parent commands

```
      --agent-mode             Enable structured errors and default TOON output for AI coding agents. Automatically enabled when a known agent environment is detected (CLAUDE_CODE, CURSOR_AGENT, etc.). Use --agent-mode=false to disable.
      --color string           Control colored output: auto (color when output is a TTY), always, or never. Respects NO_COLOR and FORCE_COLOR env vars. (default "auto")
  -d, --debug                  Log request and response diagnostics to stderr
      --dry-run                Preview the request that would be sent without executing it (output to stderr)
  -H, --header stringArray     Set a custom HTTP request header (format: "Key: Value"). Can be specified multiple times.
      --include-headers        Include HTTP response headers in the output
  -q, --jq string              Filter the response with a jq expression, e.g. '.project.id' or '.items[] | .id'. A string prints raw, as jq -r prints it; anything else prints as JSON ('| tojson' keeps a string quoted). Overrides -o: the filter reads the JSON response, and its output is the same whatever -o says
      --no-interactive         Disable all interactive features (auto-prompting, the home prompt, TUI forms)
  -o, --output-format string   Specify the output format. Options: pretty, json, yaml, table, toon. (default "pretty")
      --server-url string      Override the default server URL
      --timeout string         HTTP request timeout (e.g., 30s, 5m, 100ms)
      --token string           Voiceflow bearer token
      --usage                  Print the CLI Usage schema in KDL format
```

### SEE ALSO

* [vf session](vf_session.md)	 - Start a session with the agent, send turns, end it
