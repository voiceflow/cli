## vf session

Start a session with the agent, send turns, end it

### Synopsis

Talk to the agent one conversation at a time, as a person would.

'vf session start' begins a fresh conversation, 'vf session send' says the next thing, and 'vf session end' ends it and finds its transcript, for 'vf evaluation run'. vf remembers the session each start began as the current one for its project and environment, so a turn takes only the message. A send with none going starts one.

The session ID is the conversation's user ID: -s names a session, and -u still works.

```
vf session [flags]
```

### Options

```
  -h, --help   help for session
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

* [vf](vf.md)	 - Build, test, and operate Voiceflow AI agents from your terminal
* [vf session end](vf_session_end.md)	 - End the session, and find its transcript
* [vf session get](vf_session_get.md)	 - Show the session and its variables
* [vf session run-script](vf_session_run-script.md)	 - Run a list of messages as a fresh session
* [vf session send](vf_session_send.md)	 - Say the next thing to the agent
* [vf session start](vf_session_start.md)	 - Start a fresh conversation with the agent
* [vf session update](vf_session_update.md)	 - Set variables in the session
