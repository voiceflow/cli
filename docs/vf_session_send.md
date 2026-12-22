## vf session send

Say the next thing to the agent

### Synopsis

Say the next thing to the agent in the current session: the words after send are the message.

With no session going, vf starts one first, as 'vf session start' does, and says which. -s talks in another session. --action sends an action instead of a message, and --button presses a button the agent's last reply offered.

At a terminal, send with no message opens a chat in the session, as 'vf session start' does.

With the draft, vf compiles it when a conversation starts, and before a turn when vf edited the draft since its last compile, so the turn runs your edits. Other turns don't compile. If the draft won't compile, vf says why and sends nothing.

An edit made elsewhere, in Creator or by another client, can miss a turn. Then vf compiles after it, and warns: the next turn runs the edit. --no-compile runs the draft as last compiled. The published version is never compiled.

Clients outside vf that run the draft, such as the Dialog Manager API with the draft's version ID, run it as last compiled: after an edit, run 'vf environment compile', unless a vf session with the draft has started or taken a turn since. The web chat widget serves the published version by default, so an edit reaches it with 'vf environment publish'.

The agent gets your edits on its next turn, but in a conversation already going its earlier replies can still sway it. To try an edit cleanly, start a new session: 'vf session start'.

```
vf session send <message> [flags]
```

### Examples

```
  vf session send -p <id> -e <alias> 'What are your hours?'
  vf session send -p <id> -e <alias> --button 'Book a table'
  vf session send -p <id> -e <alias> --action '{"type":"launch"}'
```

### Options

```
      --action string              An action to send instead of a message, as JSON: {"type":"launch"} starts the conversation over, and {"type":"end","payload":{"reason":"done"}} ends it.
      --button string              Press a button the agent's last reply offered, by its label.
      --custom-action              Send --action as given when its type is none of the standard ones, such as a type a custom action step waits for. Without it, vf refuses a type it doesn't know, so a typo such as "lauch" isn't sent as an empty turn.
  -e, --environment-alias string   The environment's alias, such as main or dev; 'vf environment list' lists them. [required]
  -h, --help                       help for send
      --no-compile                 Run the draft as last compiled. Without it, vf compiles the draft before a turn that starts a conversation, and before any turn after vf edited the draft.
  -p, --project-id string          The project's ID: in Creator, under the agent's Settings → General, or from 'vf project list'. [required]
  -s, --session string             The session to talk in. Without it, the current one: the one the last 'vf session start' began.
      --show-debug                 Also show the turn's other traces: blocks, debug messages, tool calls and the like. Without it, vf shows what the agent said and counts the rest. -o json always prints every trace.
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
