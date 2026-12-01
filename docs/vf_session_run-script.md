## vf session run-script

Run a list of messages as a fresh session

### Synopsis

Run a list of user messages as one new conversation, and make it the current session.

With the draft, vf compiles it first, so the script runs your latest edits. 'vf session send' goes on from the script's last turn; --end ends the session after the script instead, and finds its transcript, for 'vf evaluation run'.

-s reuses a session ID, such as a phone number the agent expects: as with 'vf session start -s', vf ends the conversation it had and clears its state first, so the script starts clean.

```
vf session run-script [flags]
```

### Examples

```
  vf session run-script -p <id> -e <alias> --messages '["What are your hours?","Book a table for two"]'
  vf session run-script -p <id> -e <alias> --messages '["Hi","Cancel my order"]' --end
```

### Options

```
      --body string                Request body as JSON (alternative to individual flags). --body - reads it from stdin; piped stdin is read on its own only when no body flag is given. --body @file reads it from a file.
      --end                        End the session after the script, and find its transcript, as 'vf session end' does.
  -e, --environment-alias string   The environment's alias, such as main or dev; 'vf environment list' lists them. [required]
  -h, --help                       help for run-script
  -l, --launch string              How the conversation starts; payload is its only field. Leave it out for a plain launch. JSON: { payload: { persona?: string, … } }
  -m, --messages string            The user messages to send, in order, after the launch. A message is typed text, as a string or { "text": "…" }, or a button press, as { "button": "<label>" }, for a button the reply before offered. The digest shows offered buttons as "[buttons: Yes | No]". JSON: [string | { type?: string, text: string } | { type?: string, button: string }] [required]
      --no-compile                 Run the draft as last compiled. Without it, vf compiles the draft first, so the script runs your latest edits.
  -p, --project-id string          The project's ID: in Creator, under the agent's Settings → General, or from 'vf project list'. [required]
  -s, --session string             The session ID to run as: another name for --user-id. Leave both out for a new one. One used before starts over: vf ends its conversation and clears its state first.
  -u, --user-id string             The conversation user ID to run as; the agent reads it as the user_id variable. Use it when the agent expects a caller ID of a known shape, such as a phone number, and make one up: never a real customer's ID. Draft version only. Leave it out to run as a new user each time. A reused ID starts over, as with -s.
      --variables string           Variable values to set before the launch, keyed by variable name, to start as a known caller. Next to messages, not inside launch. JSON: { <key>: any }
      --version-param string       Whether to talk to the draft or the published version of the environment. Draft unless you pass it. (options: draft, published) (default "draft")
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
