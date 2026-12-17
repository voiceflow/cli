## vf

vf: Build, test, and operate Voiceflow AI agents from your terminal, your CI, or your coding agent

### Synopsis

vf: Build, test, and operate Voiceflow AI agents from your terminal, your CI, or your coding agent

```
vf [flags]
```

### Options

```
      --agent-mode             Enable structured errors and default TOON output for AI coding agents. Automatically enabled when a known agent environment is detected (CLAUDE_CODE, CURSOR_AGENT, etc.). Use --agent-mode=false to disable.
      --color string           Control colored output: auto (color when output is a TTY), always, or never. Respects NO_COLOR and FORCE_COLOR env vars. (default "auto")
  -d, --debug                  Log request and response diagnostics to stderr
      --dry-run                Preview the request that would be sent without executing it (output to stderr)
  -H, --header stringArray     Set a custom HTTP request header (format: "Key: Value"). Can be specified multiple times.
  -h, --help                   help for vf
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

* [vf agent](vf_agent.md)	 - Configure the agent's instructions, prompt and voice
* [vf analytics](vf_analytics.md)	 - See how agents are used: calls, tokens, tools
* [vf api-tool](vf_api-tool.md)	 - Manage API tools: HTTP requests the agent can make
* [vf auth](vf_auth.md)	 - Manage authentication credentials
* [vf configure](vf_configure.md)	 - Configure authentication credentials and preferences
* [vf conversation](vf_conversation.md)	 - Talk to an agent: send messages, run scripts
* [vf document](vf_document.md)	 - Manage knowledge base documents and sitemaps
* [vf environment](vf_environment.md)	 - Publish, clone, merge and compare environments
* [vf evaluation](vf_evaluation.md)	 - Create and run evaluations that score transcripts
* [vf explore](vf_explore.md)	 - Interactively browse and run commands
* [vf function](vf_function.md)	 - Write, run and manage functions
* [vf knowledge-base](vf_knowledge-base.md)	 - Query the knowledge base
* [vf mcp-server](vf_mcp-server.md)	 - Manage the MCP servers an agent connects to
* [vf mcp-tool](vf_mcp-tool.md)	 - List, inspect and run MCP server tools
* [vf playbook](vf_playbook.md)	 - Build playbooks: instructions, tools and exit paths
* [vf project](vf_project.md)	 - Create, list and manage projects
* [vf tool](vf_tool.md)	 - Manage the tools an agent and its playbooks use
* [vf transcript](vf_transcript.md)	 - Search, read and delete conversation transcripts
* [vf variable](vf_variable.md)	 - Manage the variables an agent reads and sets
* [vf version](vf_version.md)	 - Print the CLI version
* [vf whoami](vf_whoami.md)	 - Display current authentication configuration
* [vf workspace](vf_workspace.md)	 - Create, list and manage workspaces
