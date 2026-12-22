## vf session start

Start a fresh conversation with the agent

### Synopsis

Start a fresh conversation with the agent, and make it the current session.

With the draft, vf compiles it first, so the session runs your latest edits. Variables given with --var or --variables are set before the launch, as a known caller's would be. -s reuses a session ID, such as a phone number the agent expects: vf ends the conversation it had and clears its state first, so the session starts clean.

At a terminal, start goes on to a chat: each line you enter is a turn, and a button's label presses it. /end ends the session, /new starts a fresh one, and Ctrl-D leaves it going. Scripts and agents get the greeting and the session's ID.

```
vf session start [flags]
```

### Examples

```
  vf session start -p <id> -e <alias>
  vf session start -p <id> -e <alias> --var tier=gold --var visits=3
  vf session start -p <id> -e <alias> -s +15551234567 --variables '{"name":"Ana"}'
```

### Options

```
  -e, --environment-alias string   The environment's alias, such as main or dev; 'vf environment list' lists them. [required]
  -h, --help                       help for start
      --no-compile                 Run the draft as last compiled. Without it, vf compiles the draft first, so the session runs your latest edits.
      --persona string             The persona to launch as, by name.
  -p, --project-id string          The project's ID: in Creator, under the agent's Settings → General, or from 'vf project list'. [required]
  -s, --session string             The session ID, which the agent reads as user_id. Leave it out for a new one. One used before starts over: vf ends its conversation and clears its state first.
      --show-debug                 Also show the turn's other traces: blocks, debug messages, tool calls and the like. Without it, vf shows what the agent said and counts the rest. -o json always prints every trace.
      --var stringArray            A variable to set, as name=value; repeat it for more. The value is text, unless it is a JSON number, true, false or null.
      --variables string           Variables to set, as a JSON object keyed by name, such as {"tier":"gold","visits":3}. --var sets one on top. @file reads the text from a file, and - from stdin.
  -v, --version-param string       Which version to talk to: draft, your latest edits, compiled first; or published, what your live users talk to since the last 'vf environment publish'. (options: draft, published) (default "draft")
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
