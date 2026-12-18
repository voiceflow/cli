# vf

The Voiceflow CLI. Build, test, and operate AI agents on [Voiceflow](https://www.voiceflow.com), the AI agent platform for customer experience automation — from your terminal, your CI, or your coding agent.

`vf` covers the full agent lifecycle: workspaces, projects, environments, playbooks, functions, knowledge base documents, conversations, tests, evaluations, transcripts, and analytics. Every read command speaks JSON (and [TOON](https://github.com/toon-format/spec)); every failure names its own fix.

[![Built by Speakeasy](https://img.shields.io/badge/Built_by-SPEAKEASY-374151?style=for-the-badge&labelColor=f3f4f6)](https://www.speakeasy.com/?utm_source=github-com/voiceflow/cli&utm_campaign=cli)
[![License: Apache-2.0](https://img.shields.io/badge/LICENSE_//_Apache--2.0-3b5bdb?style=for-the-badge&labelColor=eff6ff)](https://opensource.org/license/Apache-2.0)

<!-- Start Summary [summary] -->
## Summary

vf: Build, test, and operate Voiceflow AI agents from your terminal, your CI, or your coding agent
<!-- End Summary [summary] -->

<!-- Start Table of Contents [toc] -->
## Table of Contents
<!-- $toc-max-depth=2 -->
* [vf](#vf)
  * [CLI Installation](#cli-installation)
  * [Quickstart: zero to a talking agent](#quickstart-zero-to-a-talking-agent)
  * [Shell Completion](#shell-completion)
  * [CLI Example Usage](#cli-example-usage)
  * [Authentication](#authentication)
  * [Browser sign-in (OAuth2)](#browser-sign-in-oauth2)
  * [Creating an account (signup)](#creating-an-account-signup)
  * [Available Commands](#available-commands)
  * [Request Body Input](#request-body-input)
  * [Server Selection](#server-selection)
  * [Output Formats](#output-formats)
  * [Error Handling](#error-handling)
  * [Diagnostics](#diagnostics)
* [Development](#development)
  * [Maturity](#maturity)
  * [Contributions](#contributions)

<!-- End Table of Contents [toc] -->

## CLI Installation

### npm

```bash
# Run without installing
npx -y @voiceflow/cli --help

# Or install globally (provides both `vf` and `voiceflow`)
npm install -g @voiceflow/cli
```

Installs a prebuilt binary for your platform (macOS, Linux, Windows — arm64 and x64) with no postinstall scripts and no compilation.

### Quick Install (Linux/macOS)

```bash
curl -fsSL https://raw.githubusercontent.com/voiceflow/cli/HEAD/scripts/install.sh | bash
```

### Quick Install (Windows PowerShell)

```powershell
iwr -useb https://raw.githubusercontent.com/voiceflow/cli/HEAD/scripts/install.ps1 | iex
```

### Go Install

Alternatively, install directly via Go:

```bash
go install github.com/voiceflow/cli/cmd/vf@latest
```

### Manual Download

Download pre-built binaries for your platform from the [releases page](https://github.com/voiceflow/cli/releases).
<!-- No CLI Installation [installation] -->

## Quickstart: zero to a talking agent

Runnable end to end by a person or by a coding agent. You need credentials and [`jq`](https://jqlang.org) (used only to pull IDs out of the JSON responses). At a terminal, `vf auth login` signs you in through the browser and stores the session for you (see [Browser sign-in](#browser-sign-in-oauth2)). For scripts, CI, and coding agents, create a **personal key** in Voiceflow under **Settings → Personal keys** (keys start with `vfp_`; they expire, default 30 days), then:

```bash
export VF_TOKEN=vfp_...   # every command also accepts --token

# 1. Pick a workspace (also proves the token works)
WORKSPACE_ID=$(vf workspace list --output-format json | jq -r '.workspaces[0].id')

# 2. Create an agent project
PROJECT_ID=$(vf project create --name "My Agent" --type webchat \
  --workspace-id "$WORKSPACE_ID" --output-format json | jq -r '.project.id')

# 3. Start a session: a conversation with the agent
#    (fresh projects have one environment, alias "main")
vf session start --project-id "$PROJECT_ID" --environment-alias main

# 4. Say something: the session goes on until you end it
vf session send --project-id "$PROJECT_ID" --environment-alias main "What can you help me with?"

# 5. End it; vf finds its transcript, for an evaluation
vf session end --project-id "$PROJECT_ID" --environment-alias main
```

At a terminal vf prints what the agent said. With `--output-format json` each turn prints the API's answer, the agent's replies as `text` traces, and the session's ID.

A new project starts from a **template**, so it answers immediately but introduces itself as a placeholder brand ("Acme Corp support") and its instructions still contain fill-in-the-blank prompts. Getting to *your* agent is the next step, not the last one: edit the instructions (`vf agent update`), add knowledge (`vf document create-url`), run tests (`vf test run create`), and publish (`vf environment publish`).

Worth knowing before you script against the CLI:

- **A session talks to the draft, what you are editing; `vf session start -v published` talks to the live version.** A new project is created with a first release already in place, so either works immediately — you do not have to publish anything first.
- **vf remembers the current session** for each project and environment, so `send`, `get`, `update` and `end` need no ID, and a `send` with none going starts one. `-s <id>` names another. A session's ID is its conversation's user ID: `vf transcript search --session <id>` lists its transcripts, and `vf evaluation run --session <id>` evaluates its newest. `vf session run-script` runs a list of messages as a fresh session. At a terminal, `vf session start` goes on to a chat, a turn a line, until `/end`; Ctrl-D leaves the session going, and `vf session send` with no message goes back to it. (`vf conversation`, which took a user ID, a version and an action in JSON on every turn, still runs for the scripts that use it.)
- **A session with the draft runs your latest edits.** The draft runs as last compiled, so vf compiles it when a session starts (`session start`, `session run-script`, a `send` that starts one), and before a turn after vf itself edited the draft (`vf agent update`, `vf playbook update`, …). Other turns don't compile. A compile takes about half a second. If the draft won't compile, vf says why and sends nothing (`error_type` `compile_failed`, exit 1). An edit made elsewhere, or while a turn runs, can miss that turn; vf then compiles after it and warns, so the next turn runs it. A conversation already going can still be swayed by its earlier replies: to try an edit cleanly, start a new session. `--no-compile` talks to the last build as it is; the published version is never compiled. Clients outside vf that run the draft, such as the Dialog Manager API with the draft's version ID, run it as last compiled: after an edit, run `vf environment compile`, unless a vf session with the draft has started or taken a turn since. The web chat widget serves the published version by default, so an edit reaches it with `vf environment publish`.
- **Pass `--output-format json` explicitly when piping.** Inside AI coding agents (`CLAUDECODE`, `CURSOR_AGENT`, …) the default output is TOON, not JSON.
- **Capture values with `--jq`**: `ID=$(vf project create … --jq .project.id)`. A string result prints raw, as `jq -r` prints it; anything else prints as JSON.
- **`vf whoami` is offline** — it shows which credential source is configured but does not validate the token. `vf workspace list` is the real check.
- **Look things up in-band**: `vf docs search "publish an environment"` and `vf docs get <page>` bring the documentation to the terminal — no browser, no auth.

<!-- Start Shell Completion [completion] -->
## Shell Completion

Shell completions are available for Bash, Zsh, Fish, and PowerShell.

### Bash

```bash
# Add to ~/.bashrc:
source <(vf completion bash)

# Or install permanently:
vf completion bash > /etc/bash_completion.d/vf
```

### Zsh

```zsh
# Add to ~/.zshrc:
source <(vf completion zsh)

# Or install permanently:
vf completion zsh > "${fpath[1]}/_vf"
```

### Fish

```fish
vf completion fish | source

# Or install permanently:
vf completion fish > ~/.config/fish/completions/vf.fish
```

### PowerShell

```powershell
vf completion powershell | Out-String | Invoke-Expression
```
<!-- End Shell Completion [completion] -->

<!-- Start CLI Example Usage [usage] -->
## CLI Example Usage

### Example

```bash
vf agent get --token 'Bearer test_token' --project-id '<id>' --environment-alias '<value>' --include-instructions false --include-prompt false

```
<!-- End CLI Example Usage [usage] -->

<!-- Start Authentication [security] -->
## Authentication

Authentication credentials can be configured in four ways (in order of priority):

### 1. Command-line flags

Pass credentials directly as flags to any command:

```bash
vf --token <value> <command> [arguments]
```

### 2. Environment variables

Set credentials via environment variables:

| Variable | Description |
|----------|-------------|
| `VF_TOKEN` | Voiceflow bearer token |

### 3. OS Keychain (recommended for workstations)

Credentials are stored securely in your operating system's keychain when you run:

```bash
vf configure
```

Secret credentials (tokens, API keys, passwords) are automatically stored in:
- **macOS**: Keychain
- **Linux**: GNOME Keyring / KWallet (via D-Bus Secret Service)
- **Windows**: Windows Credential Locker

If no keychain is available (e.g., in CI environments), credentials fall back to the config file.

### 4. Configuration file

Run the interactive `configure` command to store non-secret settings:

```bash
vf configure
```

Configuration is stored in `~/.config/vf/config.yaml`.
<!-- End Authentication [security] -->

<!-- The section below is hand-written; it sits outside the generated markers above so `speakeasy run` does not overwrite it. -->
## Browser sign-in (OAuth2)

Instead of pasting a personal access token, sign in through the browser:

```bash
vf auth login
```

This runs an OAuth2 authorization code flow with PKCE against
`https://auth-api.voiceflow.com`: the CLI opens your browser, receives the
authorization code on a loopback listener (`http://127.0.0.1:5133x/oauth/callback`),
and exchanges it for an access and refresh token. Later commands refresh the
access token automatically as it nears expiry, so the session keeps working
without another sign-in.

| Command | What it does |
|---------|--------------|
| `vf auth login` | Sign in through the browser |
| `vf auth signup` | Create an account in the browser, then sign in (see [below](#creating-an-account-signup)) |
| `vf auth login --no-browser` | Print the sign-in URL instead of opening a browser (headless machines) |
| `vf auth login --token <value>` | Store a bearer token non-interactively, no browser |
| `vf auth login --manual` | Prompt for a bearer token instead of signing in |
| `vf auth whoami` | Show the configured credential and the current session |
| `vf auth logout` | Clear the session and every stored credential |

Other flags: `--scope` (repeatable) requests specific scopes instead of the
ones the authorization server advertises, and `--login-timeout` bounds the wait
for the browser (default 5m).

**Signing in over SSH.** `--no-browser` only stops the CLI from launching a
browser; the callback listener still runs on the *remote* host's loopback
interface, so a URL opened on your workstation would redirect to your
workstation instead. Forward the callback port to the remote host first:

```bash
ssh -L 51330:127.0.0.1:51330 remote-host
vf auth login --no-browser   # then open the printed URL locally
```

The CLI binds the first free port of 51330-51333, so forward the port you
intend it to use and keep the others occupied or unforwarded.

**Signing in from an AI coding agent.** In agent mode `vf auth login` never
launches a browser, because the agent is not the one signing in. It prints the
authorization URL as a JSON event on stderr as soon as the URL exists, for the
agent to hand to the user, then keeps waiting for them to finish and prints a
second event once the session is stored — so run it in the background and read
its output. The callback still lands on this host's loopback interface, so the
same-host rule above applies: an agent running remotely needs the callback port
forwarded, or the wait times out.

**Where the tokens live.** Access and refresh tokens go to the OS keychain —
macOS Keychain, Windows Credential Manager, Linux Secret Service — under
separate entries. On a machine with no keychain (headless Linux, containers)
they fall back to `~/.config/vf/oauth.json`, written with owner-only
permissions. Session metadata that is not secret (issuer, scopes, expiry, and
the cached public client registration) is always kept in
`~/.config/vf/oauth.json` and `~/.config/vf/oauth-client.json`.

**Precedence.** An active browser session outranks a token stored by
`vf configure` or `vf auth login --token`, because it is refreshed on demand.
A `--token` flag or a `VF_TOKEN` environment variable still wins over both, so
CI keeps behaving exactly as before, and a token in the environment also
outranks a session an agent-mode login just stored.

**Pointing at another authorization server.** `VF_OAUTH_ISSUER`,
`VF_OAUTH_CLIENT_ID`, `VF_OAUTH_RESOURCE`, `VF_OAUTH_SCOPES`, and
`VF_OAUTH_REDIRECT_URI` override the defaults. With no `VF_OAUTH_CLIENT_ID`
set, the CLI registers itself as a public client through the authorization
server's dynamic client registration endpoint and caches the resulting
`client_id` for later logins.

<!-- The section below is hand-written; it sits outside the generated markers so `speakeasy run` does not overwrite it. -->
## Creating an account (signup)

No Voiceflow account yet? Create one from the terminal:

```bash
vf auth signup
vf auth signup --email you@example.com   # prefill the signup form
vf auth login --signup                   # the same thing
```

This is the [browser sign-in](#browser-sign-in-oauth2) flow, except that the
CLI asks the authorization server for its signup screen (`prompt=create`, with
`--email` sent as `login_hint`). You create the account in your browser —
including the terms and the emailed verification code — and the CLI stores the
session exactly as `vf auth login` does. The CLI never asks for or handles a
password.

Signup waits up to 15 minutes for the browser by default, since it includes
email verification; `--login-timeout` changes that. `--no-browser` and
`--scope` work as they do for `vf auth login`, and the SSH advice above applies
too. When signup completes, the CLI shows who is signed in, lists your
workspaces (the first one is created in the background, so it retries briefly),
and prints some next steps.

If the authorization server does not advertise `create` in
`prompt_values_supported`, the CLI prints a warning and continues as an
ordinary sign-in.

In agent mode the first JSON event has `status: "awaiting_signup"`, and its
hints tell the agent that the user creates the account in their own browser.
The final `signed_in` event adds `account`, `workspaces`, and `next_steps`.

The URL the CLI opens, for signup and for browser sign-in alike, carries
attribution parameters: `utm_source=voiceflow_cli`, `utm_medium=product`,
`utm_campaign=cli_signup`, `utm_content=signup` or `login`, and `cli_agent`,
which names the coding agent running the CLI (`claude_code`, `codex`, …) or is
`none`.

<!-- Start Available Commands [operations] -->
## Available Commands

<details open>
<summary>Available commands</summary>

### [agent](docs/vf_agent.md)

* [`get`](docs/vf_agent_get.md) - Get agent
* [`update`](docs/vf_agent_update.md) - Update agent
* [`add-workflow`](docs/vf_agent_add-workflow.md) - Add agent workflow
* [`update-workflow`](docs/vf_agent_update-workflow.md) - Update agent workflow
* [`remove-workflow`](docs/vf_agent_remove-workflow.md) - Remove agent workflow
* [`read-instructions`](docs/vf_agent_read-instructions.md) - Read agent instructions
* [`patch-instructions`](docs/vf_agent_patch-instructions.md) - Patch agent instructions
* [`search-instructions`](docs/vf_agent_search-instructions.md) - Search agent instructions
* [`read-prompt`](docs/vf_agent_read-prompt.md) - Read the global prompt
* [`patch-prompt`](docs/vf_agent_patch-prompt.md) - Patch the global prompt
* [`search-prompt`](docs/vf_agent_search-prompt.md) - Search the global prompt
* [`add-tool-message`](docs/vf_agent_add-tool-message.md) - Add agent tool message
* [`update-tool-message`](docs/vf_agent_update-tool-message.md) - Update agent tool message
* [`delete-tool-message`](docs/vf_agent_delete-tool-message.md) - Delete agent tool message
* [`patch-pronunciation`](docs/vf_agent_patch-pronunciation.md) - Patch pronunciation dictionary
* [`search-voices`](docs/vf_agent_search-voices.md) - Search voices
* [`patch-voices`](docs/vf_agent_patch-voices.md) - Patch voices
* [`get-initialization-workflow`](docs/vf_agent_get-initialization-workflow.md) - Get initialization workflow
* [`set-initialization-workflow`](docs/vf_agent_set-initialization-workflow.md) - Set initialization workflow

### [workflow](docs/vf_workflow.md)

* [`list`](docs/vf_workflow_list.md) - List workflows
* [`create`](docs/vf_workflow_create.md) - Create workflow
* [`get`](docs/vf_workflow_get.md) - Get workflow
* [`update`](docs/vf_workflow_update.md) - Update workflow
* [`delete`](docs/vf_workflow_delete.md) - Delete workflow
* [`get-step`](docs/vf_workflow_get-step.md) - Get workflow step
* [`update-step`](docs/vf_workflow_update-step.md) - Update workflow step
* [`delete-step`](docs/vf_workflow_delete-step.md) - Delete workflow step
* [`get-raw`](docs/vf_workflow_get-raw.md) - Get raw workflow
* [`duplicate`](docs/vf_workflow_duplicate.md) - Duplicate workflow
* [`link`](docs/vf_workflow_link.md) - Link a port
* [`unlink`](docs/vf_workflow_unlink.md) - Unlink a port
* [`link-many`](docs/vf_workflow_link-many.md) - Link many ports
* [`create-block`](docs/vf_workflow_create-block.md) - Create block
* [`add-blocks`](docs/vf_workflow_add-blocks.md) - Add workflow blocks
* [`update-block`](docs/vf_workflow_update-block.md) - Update block
* [`delete-block`](docs/vf_workflow_delete-block.md) - Delete workflow block
* [`arrange-blocks`](docs/vf_workflow_arrange-blocks.md) - Arrange workflow blocks
* [`split-block`](docs/vf_workflow_split-block.md) - Split workflow block
* [`insert-step`](docs/vf_workflow_insert-step.md) - Insert workflow step
* [`add-branch`](docs/vf_workflow_add-branch.md) - Add workflow branch
* [`update-branch`](docs/vf_workflow_update-branch.md) - Update workflow branch
* [`delete-branch`](docs/vf_workflow_delete-branch.md) - Delete workflow branch
* [`add-actions`](docs/vf_workflow_add-actions.md) - Add port actions
* [`reorder-actions`](docs/vf_workflow_reorder-actions.md) - Reorder port actions
* [`replace-action`](docs/vf_workflow_replace-action.md) - Replace port action

### [playbook](docs/vf_playbook.md)

* [`list`](docs/vf_playbook_list.md) - List playbooks
* [`create`](docs/vf_playbook_create.md) - Create playbook
* [`get`](docs/vf_playbook_get.md) - Get playbook
* [`update`](docs/vf_playbook_update.md) - Update playbook
* [`delete`](docs/vf_playbook_delete.md) - Delete playbook
* [`read-instructions`](docs/vf_playbook_read-instructions.md) - Read playbook instructions
* [`patch-instructions`](docs/vf_playbook_patch-instructions.md) - Patch playbook instructions
* [`search-instructions`](docs/vf_playbook_search-instructions.md) - Search playbook instructions
* [`duplicate`](docs/vf_playbook_duplicate.md) - Duplicate playbook
* [`add-tool-message`](docs/vf_playbook_add-tool-message.md) - Add playbook tool message
* [`update-tool-message`](docs/vf_playbook_update-tool-message.md) - Update playbook tool message
* [`delete-tool-message`](docs/vf_playbook_delete-tool-message.md) - Delete playbook tool message

#### [playbook-path](docs/vf_playbook_playbook-path.md)

* [`list`](docs/vf_playbook_playbook-path_list.md) - List exit paths
* [`create`](docs/vf_playbook_playbook-path_create.md) - Create exit path
* [`update`](docs/vf_playbook_playbook-path_update.md) - Update exit path
* [`delete`](docs/vf_playbook_playbook-path_delete.md) - Delete exit path

### [tool](docs/vf_tool.md)

* [`list`](docs/vf_tool_list.md) - List tools
* [`create`](docs/vf_tool_create.md) - Create tool
* [`get`](docs/vf_tool_get.md) - Get tool
* [`update`](docs/vf_tool_update.md) - Update tool
* [`delete`](docs/vf_tool_delete.md) - Delete tool
* [`move`](docs/vf_tool_move.md) - Move tool

### [workspace](docs/vf_workspace.md)

* [`list`](docs/vf_workspace_list.md) - List workspaces
* [`create`](docs/vf_workspace_create.md) - Create workspace
* [`get`](docs/vf_workspace_get.md) - Get workspace
* [`update`](docs/vf_workspace_update.md) - Update workspace
* [`delete`](docs/vf_workspace_delete.md) - Delete workspace

### [project](docs/vf_project.md)

* [`list`](docs/vf_project_list.md) - List projects
* [`create`](docs/vf_project_create.md) - Create project
* [`get`](docs/vf_project_get.md) - Get project
* [`update`](docs/vf_project_update.md) - Update project
* [`delete`](docs/vf_project_delete.md) - Delete project

### [environment](docs/vf_environment.md)

* [`list`](docs/vf_environment_list.md) - List environments
* [`merge`](docs/vf_environment_merge.md) - Merge environments
* [`update-traffic-split`](docs/vf_environment_update-traffic-split.md) - Update traffic split
* [`get`](docs/vf_environment_get.md) - Get environment
* [`update`](docs/vf_environment_update.md) - Update environment
* [`delete`](docs/vf_environment_delete.md) - Delete environment
* [`diff`](docs/vf_environment_diff.md) - Diff environment
* [`audit-wiring`](docs/vf_environment_audit-wiring.md) - Audit environment wiring
* [`search-text`](docs/vf_environment_search-text.md) - Search project text
* [`compile`](docs/vf_environment_compile.md) - Compile environment
* [`clone`](docs/vf_environment_clone.md) - Clone environment
* [`publish`](docs/vf_environment_publish.md) - Publish environment

### [message](docs/vf_message.md)

* [`get-many`](docs/vf_message_get-many.md) - Get many messages
* [`get`](docs/vf_message_get.md) - Get message
* [`delete`](docs/vf_message_delete.md) - Delete message
* [`update`](docs/vf_message_update.md) - Reorder message variants
* [`create`](docs/vf_message_create.md) - Create message
* [`add-variant`](docs/vf_message_add-variant.md) - Add message variant
* [`update-variant`](docs/vf_message_update-variant.md) - Update message variant
* [`delete-variant`](docs/vf_message_delete-variant.md) - Delete message variant

### [prompt](docs/vf_prompt.md)

* [`get-many`](docs/vf_prompt_get-many.md) - Get many prompts
* [`get`](docs/vf_prompt_get.md) - Get prompt
* [`update`](docs/vf_prompt_update.md) - Update prompt
* [`delete`](docs/vf_prompt_delete.md) - Delete prompt
* [`create`](docs/vf_prompt_create.md) - Create prompt
* [`update-settings`](docs/vf_prompt_update-settings.md) - Update prompt settings

### [variable](docs/vf_variable.md)

* [`list`](docs/vf_variable_list.md) - List variables
* [`create`](docs/vf_variable_create.md) - Create variable
* [`get`](docs/vf_variable_get.md) - Get variable
* [`update`](docs/vf_variable_update.md) - Update variable
* [`delete`](docs/vf_variable_delete.md) - Delete variable

### [api-tool](docs/vf_api-tool.md)

* [`list`](docs/vf_api-tool_list.md) - List API tools
* [`create`](docs/vf_api-tool_create.md) - Create API tool
* [`get`](docs/vf_api-tool_get.md) - Get API tool
* [`update`](docs/vf_api-tool_update.md) - Update API tool
* [`delete`](docs/vf_api-tool_delete.md) - Delete API tool
* [`get-schema`](docs/vf_api-tool_get-schema.md) - Get API tool schema
* [`execute`](docs/vf_api-tool_execute.md) - Execute API tool

#### [api-tool-variable](docs/vf_api-tool_api-tool-variable.md)

* [`list`](docs/vf_api-tool_api-tool-variable_list.md) - List variables
* [`create`](docs/vf_api-tool_api-tool-variable_create.md) - Create variable
* [`get`](docs/vf_api-tool_api-tool-variable_get.md) - Get variable
* [`update`](docs/vf_api-tool_api-tool-variable_update.md) - Update variable
* [`delete`](docs/vf_api-tool_api-tool-variable_delete.md) - Delete variable

### [transcript](docs/vf_transcript.md)

* [`search`](docs/vf_transcript_search.md) - Search transcripts
* [`grep`](docs/vf_transcript_grep.md) - Grep transcripts
* [`get`](docs/vf_transcript_get.md) - Get transcript
* [`delete`](docs/vf_transcript_delete.md) - Delete transcript
* [`files`](docs/vf_transcript_files.md) - List transcript files
* [`query-logs`](docs/vf_transcript_query-logs.md) - Query transcript logs

#### [property](docs/vf_transcript_property.md)

* [`list`](docs/vf_transcript_property_list.md) - List properties
* [`create`](docs/vf_transcript_property_create.md) - Create property
* [`get`](docs/vf_transcript_property_get.md) - Get property
* [`update`](docs/vf_transcript_property_update.md) - Update property
* [`delete`](docs/vf_transcript_property_delete.md) - Delete property
* [`set-value`](docs/vf_transcript_property_set-value.md) - Set property value

### [function](docs/vf_function.md)

* [`list`](docs/vf_function_list.md) - List functions
* [`create`](docs/vf_function_create.md) - Create function
* [`get`](docs/vf_function_get.md) - Get function
* [`update`](docs/vf_function_update.md) - Update function
* [`delete`](docs/vf_function_delete.md) - Delete function
* [`patch-code`](docs/vf_function_patch-code.md) - Patch function code
* [`get-schema`](docs/vf_function_get-schema.md) - Get function schema
* [`execute`](docs/vf_function_execute.md) - Execute function
* [`check`](docs/vf_function_check.md) - Check function

#### [function-variable](docs/vf_function_function-variable.md)

* [`list`](docs/vf_function_function-variable_list.md) - List variables
* [`create`](docs/vf_function_function-variable_create.md) - Create variable
* [`get`](docs/vf_function_function-variable_get.md) - Get variable
* [`update`](docs/vf_function_function-variable_update.md) - Update variable
* [`delete`](docs/vf_function_function-variable_delete.md) - Delete variable

#### [function-path](docs/vf_function_function-path.md)

* [`list`](docs/vf_function_function-path_list.md) - List paths
* [`create`](docs/vf_function_function-path_create.md) - Create path
* [`get`](docs/vf_function_function-path_get.md) - Get path
* [`update`](docs/vf_function_function-path_update.md) - Update path
* [`delete`](docs/vf_function_function-path_delete.md) - Delete path

### [evaluation](docs/vf_evaluation.md)

* [`list`](docs/vf_evaluation_list.md) - List evaluations
* [`create`](docs/vf_evaluation_create.md) - Create evaluation
* [`get`](docs/vf_evaluation_get.md) - Get evaluation
* [`update`](docs/vf_evaluation_update.md) - Update evaluation
* [`delete`](docs/vf_evaluation_delete.md) - Delete evaluation
* [`run`](docs/vf_evaluation_run.md) - Run evaluation
* [`queue-runs`](docs/vf_evaluation_queue-runs.md) - Queue evaluation runs

### [document](docs/vf_document.md)

* [`list`](docs/vf_document_list.md) - List documents
* [`list-changes`](docs/vf_document_list-changes.md) - List document changes
* [`create-url`](docs/vf_document_create-url.md) - Create URL document
* [`create-text`](docs/vf_document_create-text.md) - Create text document
* [`create-table`](docs/vf_document_create-table.md) - Create table document
* [`preview-sitemap`](docs/vf_document_preview-sitemap.md) - Preview sitemap URLs
* [`create-sitemap`](docs/vf_document_create-sitemap.md) - Create documents from sitemap
* [`create-managed-sitemap`](docs/vf_document_create-managed-sitemap.md) - Create managed sitemap
* [`update-managed-sitemap`](docs/vf_document_update-managed-sitemap.md) - Update managed sitemap
* [`get`](docs/vf_document_get.md) - Get document
* [`delete`](docs/vf_document_delete.md) - Delete document
* [`update`](docs/vf_document_update.md) - Update document

#### [document-folder](docs/vf_document_document-folder.md)

* [`list`](docs/vf_document_document-folder_list.md) - List document folders
* [`create`](docs/vf_document_document-folder_create.md) - Create document folder
* [`update`](docs/vf_document_document-folder_update.md) - Update document folder
* [`delete`](docs/vf_document_document-folder_delete.md) - Delete document folder

### [integration](docs/vf_integration.md)

* [`list`](docs/vf_integration_list.md) - List integrations
* [`connect`](docs/vf_integration_connect.md) - Connect integration
* [`disconnect`](docs/vf_integration_disconnect.md) - Disconnect integration
* [`get-schema`](docs/vf_integration_get-schema.md) - Get integration tool schemas
* [`add-tool`](docs/vf_integration_add-tool.md) - Add integration tool
* [`execute`](docs/vf_integration_execute.md) - Execute integration tool

### [mcp-server](docs/vf_mcp-server.md)

* [`list`](docs/vf_mcp-server_list.md) - List MCP servers
* [`create`](docs/vf_mcp-server_create.md) - Create MCP server
* [`get`](docs/vf_mcp-server_get.md) - Get MCP server
* [`update`](docs/vf_mcp-server_update.md) - Update MCP server
* [`delete`](docs/vf_mcp-server_delete.md) - Delete MCP server
* [`sync`](docs/vf_mcp-server_sync.md) - Sync MCP server

### [mcp-tool](docs/vf_mcp-tool.md)

* [`list`](docs/vf_mcp-tool_list.md) - List MCP tools
* [`get`](docs/vf_mcp-tool_get.md) - Get MCP tool
* [`get-schema`](docs/vf_mcp-tool_get-schema.md) - Get MCP tool schema
* [`execute`](docs/vf_mcp-tool_execute.md) - Execute MCP tool

### [secret](docs/vf_secret.md)

* [`list`](docs/vf_secret_list.md) - List secrets
* [`create`](docs/vf_secret_create.md) - Create secret
* [`list-overrides`](docs/vf_secret_list-overrides.md) - List secret overrides
* [`delete`](docs/vf_secret_delete.md) - Delete secret
* [`set-value`](docs/vf_secret_set-value.md) - Set secret value

### [knowledge-base](docs/vf_knowledge-base.md)

* [`query`](docs/vf_knowledge-base_query.md) - Query knowledge base

### [session](docs/vf_session.md)

* [`start`](docs/vf_session_start.md) - Start a fresh conversation with the agent
* [`send`](docs/vf_session_send.md) - Say the next thing to the agent
* [`update`](docs/vf_session_update.md) - Set variables in the session
* [`get`](docs/vf_session_get.md) - Show the session and its variables
* [`end`](docs/vf_session_end.md) - End the session, and find its transcript
* [`run-script`](docs/vf_session_run-script.md) - Run a list of messages as a fresh session

### [credits](docs/vf_credits.md)

* [`get`](docs/vf_credits_get.md) - Get credits

### [analytics](docs/vf_analytics.md)

### [query](docs/vf_analytics_query.md)

* [`call-count`](docs/vf_analytics_query_call-count.md) - Query call count
* [`call-duration`](docs/vf_analytics_query_call-duration.md) - Query call duration
* [`workspace-transcript-count`](docs/vf_analytics_query_workspace-transcript-count.md) - Query workspace transcript count
* [`project-transcript-count`](docs/vf_analytics_query_project-transcript-count.md) - Query project transcript count
* [`project-transcript-cost`](docs/vf_analytics_query_project-transcript-cost.md) - Query transcript cost
* [`workspace-interaction-count`](docs/vf_analytics_query_workspace-interaction-count.md) - Query workspace interaction count
* [`project-interaction-count`](docs/vf_analytics_query_project-interaction-count.md) - Query project interaction count
* [`organization-token-usage`](docs/vf_analytics_query_organization-token-usage.md) - Query organization token usage
* [`workspace-token-usage`](docs/vf_analytics_query_workspace-token-usage.md) - Query workspace token usage
* [`project-token-usage`](docs/vf_analytics_query_project-token-usage.md) - Query project token usage
* [`hourly-organization-token-usage`](docs/vf_analytics_query_hourly-organization-token-usage.md) - Query hourly organization cost
* [`hourly-project-token-usage`](docs/vf_analytics_query_hourly-project-token-usage.md) - Query hourly project cost
* [`daily-token-usage`](docs/vf_analytics_query_daily-token-usage.md) - Query daily cost
* [`entity-token-usage`](docs/vf_analytics_query_entity-token-usage.md) - Query entity cost
* [`category-token-usage`](docs/vf_analytics_query_category-token-usage.md) - Query category cost
* [`playbook-usage`](docs/vf_analytics_query_playbook-usage.md) - Query playbook usage
* [`workflow-usage`](docs/vf_analytics_query_workflow-usage.md) - Query workflow usage
* [`prompt-usage`](docs/vf_analytics_query_prompt-usage.md) - Query prompt usage
* [`intent-usage`](docs/vf_analytics_query_intent-usage.md) - Query intent usage
* [`function-usage`](docs/vf_analytics_query_function-usage.md) - Query function usage
* [`api-tool-usage`](docs/vf_analytics_query_api-tool-usage.md) - Query API tool usage
* [`mcp-tool-usage`](docs/vf_analytics_query_mcp-tool-usage.md) - Query MCP tool usage
* [`knowledge-base-document-usage`](docs/vf_analytics_query_knowledge-base-document-usage.md) - Query knowledge base document usage
* [`integration-usage`](docs/vf_analytics_query_integration-usage.md) - Query integration usage
* [`unique-user-count`](docs/vf_analytics_query_unique-user-count.md) - Query unique user count
* [`objective-metrics`](docs/vf_analytics_query_objective-metrics.md) - Query objective metrics
* [`topics`](docs/vf_analytics_query_topics.md) - Query topics
* [`topic-details`](docs/vf_analytics_query_topic-details.md) - Query topic details

### [test](docs/vf_test.md)

* [`list`](docs/vf_test_list.md) - List tests
* [`create`](docs/vf_test_create.md) - Create test
* [`get`](docs/vf_test_get.md) - Get test
* [`update`](docs/vf_test_update.md) - Update test
* [`delete`](docs/vf_test_delete.md) - Delete test

#### [turn](docs/vf_test_turn.md)

* [`list`](docs/vf_test_turn_list.md) - List turns
* [`create`](docs/vf_test_turn_create.md) - Create turn
* [`get`](docs/vf_test_turn_get.md) - Get turn
* [`update`](docs/vf_test_turn_update.md) - Update turn
* [`delete`](docs/vf_test_turn_delete.md) - Delete turn

#### [check](docs/vf_test_check.md)

* [`list`](docs/vf_test_check_list.md) - List checks
* [`create`](docs/vf_test_check_create.md) - Create check
* [`get`](docs/vf_test_check_get.md) - Get check
* [`update`](docs/vf_test_check_update.md) - Update check
* [`delete`](docs/vf_test_check_delete.md) - Delete check

#### [test-folder](docs/vf_test_test-folder.md)

* [`list`](docs/vf_test_test-folder_list.md) - List test folders

#### [run](docs/vf_test_run.md)

* [`search`](docs/vf_test_run_search.md) - Search runs
* [`create`](docs/vf_test_run_create.md) - Create run
* [`create-suite`](docs/vf_test_run_create-suite.md) - Run test suite
* [`cancel`](docs/vf_test_run_cancel.md) - Cancel runs
* [`wait`](docs/vf_test_run_wait.md) - Wait for runs
* [`wait-suite`](docs/vf_test_run_wait-suite.md) - Wait for test suite
* [`get`](docs/vf_test_run_get.md) - Get run
* [`query-logs`](docs/vf_test_run_query-logs.md) - Query run logs

### [persona](docs/vf_persona.md)

* [`list`](docs/vf_persona_list.md) - List personas
* [`create`](docs/vf_persona_create.md) - Create persona
* [`get`](docs/vf_persona_get.md) - Get persona
* [`update`](docs/vf_persona_update.md) - Update persona
* [`delete`](docs/vf_persona_delete.md) - Delete persona

### [widget](docs/vf_widget.md)

* [`get`](docs/vf_widget_get.md) - Get widget
* [`update`](docs/vf_widget_update.md) - Update widget
* [`get-snippet`](docs/vf_widget_get-snippet.md) - Get widget snippet

### [phone-number](docs/vf_phone-number.md)

* [`list`](docs/vf_phone-number_list.md) - List phone numbers
* [`create`](docs/vf_phone-number_create.md) - Create phone number
* [`get`](docs/vf_phone-number_get.md) - Get phone number
* [`update`](docs/vf_phone-number_update.md) - Update phone number
* [`delete`](docs/vf_phone-number_delete.md) - Delete phone number
* [`assign`](docs/vf_phone-number_assign.md) - Assign phone number
* [`unassign`](docs/vf_phone-number_unassign.md) - Unassign phone number

### [event](docs/vf_event.md)

* [`list`](docs/vf_event_list.md) - List events
* [`create`](docs/vf_event_create.md) - Create event
* [`get`](docs/vf_event_get.md) - Get event
* [`update`](docs/vf_event_update.md) - Update event
* [`delete`](docs/vf_event_delete.md) - Delete event

### [billing](docs/vf_billing.md)

### [subscription](docs/vf_billing_subscription.md)

* [`get`](docs/vf_billing_subscription_get.md) - Get subscription
* [`update`](docs/vf_billing_subscription_update.md) - Update subscription
* [`estimate`](docs/vf_billing_subscription_estimate.md) - Estimate subscription change

### [billing-credits](docs/vf_billing_billing-credits.md)

* [`get`](docs/vf_billing_billing-credits_get.md) - Get credits
* [`update`](docs/vf_billing_billing-credits_update.md) - Update credits
* [`top-up`](docs/vf_billing_billing-credits_top-up.md) - Top up credits

### [limits](docs/vf_billing_limits.md)

* [`get`](docs/vf_billing_limits_get.md) - Get limits

</details>
<!-- End Available Commands [operations] -->

<!-- Start Request Body Input [stdinpiping] -->
## Request Body Input

Operations that accept a request body support three input methods, with a clear priority chain:

### Individual flags (highest priority)

```bash
vf <command> --name "Jane" --age 30
```

### `--body` flag

Provide the entire request body as a JSON string:

```bash
vf <command> --body '{"name": "John", "age": 30}'
```

Individual flags override `--body` values:

```bash
# Result: {name: "Jane", age: 30}
vf <command> --body '{"name": "John", "age": 30}' --name "Jane"
```

### Stdin

With no body flags, piped JSON is the body:

```bash
echo '{"name": "John", "age": 30}' | vf <command>

# Read body from a file
vf <command> < request.json

# Pipe from another command
curl -s https://example.com/data.json | vf <command>
```

Body flags turn stdin off, so a command run from a script or a loop never takes input that wasn't meant for it:

```bash
# Each pass gets its own line; vf leaves the rest for the loop
cat names.txt | while read -r name; do vf <command> --name "$name"; done
```

To merge piped JSON with flags, read it with `--body -`. Individual flags still win:

```bash
# Result: {name: "Jane", age: 30}
echo '{"name": "John", "age": 30}' | vf <command> --body - --name "Jane"
```

### Priority

When multiple input methods are used, the priority is:

| Priority | Source | Description |
|----------|--------|-------------|
| 1 (highest) | Individual flags | `--name "Jane"` always wins |
| 2 | `--body` flag | Whole-body JSON via flag, or stdin with `--body -` |
| 3 (lowest) | Stdin | Piped JSON, read only when no body flag is given |
<!-- End Request Body Input [stdinpiping] -->

<!-- Start Server Selection [server] -->
## Server Selection

### Override Server URL

Use `--server-url` to override the server URL entirely, bypassing any named or indexed server selection:

```bash
vf --server-url https://custom-api.example.com <command> [arguments]
```

**Precedence**: `--server-url` > `--server` > default
<!-- End Server Selection [server] -->

Credentials `vf` stores (the session from `vf auth login`, or a token in the keychain or config file) are only sent to `https://*.voiceflow.com`, or to the API the session was issued for. When `--server-url` or `VF_SERVER_URL` points anywhere else, `vf` refuses to send them. To use another server, pass a token for it with `--token` or `VF_TOKEN`.

<!-- Start Output Formats [output-formats] -->
## Output Formats

Every command supports a `--output-format` flag that controls how the response is rendered to stdout.

### Available formats

| Format | Flag | Description |
|--------|------|-------------|
| Pretty | `--output-format pretty` (default) | Aligned key-value pairs with color, nested indentation. Human-readable at a glance. |
| JSON | `--output-format json` | JSON output. Passthrough when the response is already JSON (preserves original field order and numeric precision). Falls back to typed marshaling otherwise. |
| YAML | `--output-format yaml` | YAML output via standard marshaling. |
| Table | `--output-format table` | Tabular output for array responses. |
| TOON | `--output-format toon` | [Token-Oriented Object Notation](https://github.com/toon-format/spec) — a compact, line-oriented format that typically uses 30–60% fewer tokens than JSON. Well-suited for piping responses into LLM prompts. |

```bash
# Default pretty output
vf <command>

# Machine-readable JSON
vf <command> --output-format json

# TOON for LLM-friendly compact output
vf <command> --output-format toon

# Pipe JSON to jq without using --output-format
vf <command> --output-format json | jq '.fieldName'
```

### jq filtering

Use `--jq` to filter or transform the response inline using a [jq](https://jqlang.org) expression. A string result prints raw, as `jq -r` and `gh --jq` print it, so it can be captured as is; any other result prints as JSON (`| tojson` keeps a string quoted). `--jq` overrides `--output-format`:

```bash
# Extract a single field
vf <command> --jq '.name'

# Filter an array
vf <command> --jq '.items[] | select(.active == true)'
```

### Color control

Use `--color` to control terminal colors:

| Value | Behavior |
|-------|----------|
| `auto` (default) | Color when stdout is a TTY, plain text otherwise |
| `always` | Always colorize |
| `never` | Never colorize |

The `NO_COLOR` and `FORCE_COLOR` environment variables are also respected.

### Streaming and pagination

When using `--all` (pagination) or streaming operations, output is written incrementally as items arrive:

| Format | Streaming behavior |
|--------|-------------------|
| `json` | One compact JSON object per line ([NDJSON](https://github.com/ndjson/ndjson-spec)) |
| `yaml` | YAML documents separated by `---` |
| `toon` | One TOON-encoded object per block, separated by blank lines |
| `pretty` (default) | Pretty-printed items separated by blank lines |
<!-- End Output Formats [output-formats] -->

<!-- Start Error Handling [errors] -->
## Error Handling

Each kind of failure has its own exit code, so a script can tell them apart without reading stderr:

| Exit Code | Meaning |
|-----------|---------|
| `0` | Success |
| `1` | Any other failure, including API errors not listed below |
| `2` | Usage error, caught before any request: an unknown or invalid flag, a missing required flag, a bad argument |
| `3` | Authentication: not signed in, no token, HTTP 401, an expired session |
| `4` | Not found: HTTP 404 |
| `5` | Timed out: `--timeout`, or a wait's `--max-wait` ran out with runs still going |
| `6` | A test run didn't pass: `test run wait`, `test run wait-suite`, `test run create-suite --wait`; or a case of `function check` didn't |

`vf --help` lists them too.

A write whose `{token}` names no variable or entity, or whose backticked mention names no attached tool, still succeeds: it keeps them as text, exits `0`, and its answer lists them in `unresolvedReferences` and `unresolvedMentions`. `--strict` on `agent update`, `playbook create`, `prompt update` and the other commands that write such text makes it exit `1` instead, with `error_type` `unresolved_references`, after the answer prints. The change is saved either way, so don't run a create again because of it.

In agent mode, and with `-o json` or `--jq`, an error is printed to stderr as one JSON object, with the same keys whether vf found the problem itself or the API answered with it:

| Key | When | Meaning |
|-----|------|---------|
| `error` | always | The headline a person sees: `Couldn't get project · HTTP 404 Not Found` |
| `error_type` | always | The kind of failure: `not_found`, `missing_flag`, `validation_error`, … |
| `exit_code` | always | The code the process exits with |
| `message` | always | What went wrong, in one line: the API's own message, or the headline |
| `hints` | always | What to do next; an empty list when there is nothing to add |
| `explanation` | when vf can tell | Why it failed |
| `details` | when the API names fields, or flags are missing | The fields the request was refused for: `field`, the `flag` that sets it, `message`, `code`. A `missing_flag` error lists every missing flag here |
| `docs_url` | for most commands | The page that covers the command |
| `status_code` | when a response came back | The HTTP status |
| `body` | when a response came back | The response body as the API sent it, its own keys (such as `statusCode`) included |

```json
{
  "error": "Couldn't get project · HTTP 404 Not Found",
  "error_type": "not_found",
  "exit_code": 4,
  "message": "Project not found",
  "explanation": "Check --project-id abc: it may be wrong, or belong to another workspace or environment.",
  "hints": ["'vf project list' lists the IDs you can use"],
  "docs_url": "https://www.voiceflow.com/docs/cli/commands/project",
  "status_code": 404,
  "body": { "statusCode": 404, "message": "Project not found" }
}
```

On success, the response data is printed to **stdout**. On failure, error details are printed to **stderr**.

```bash
# Capture output and handle errors
vf ... > output.json 2> error.log
case $? in
  0) ;;
  4) echo "Not found" ;;
  5) echo "Timed out; try again" ;;
  *) echo "Failed, see error.log" ;;
esac
```
<!-- End Error Handling [errors] -->

<!-- Start Diagnostics [diagnostics] -->
## Diagnostics

The CLI includes two diagnostic flags available on all commands:

### Dry Run

Preview what would be sent without making any network calls:

```bash
vf <command> --dry-run
```

Output goes to stderr and includes:
- HTTP method and URL
- Request headers (sensitive values redacted)
- Request body preview (sensitive fields redacted)

The command exits successfully without contacting the API. This is useful for verifying request construction before executing.

### Debug

Log request and response diagnostics while running normally:

```bash
vf <command> --debug
```

Debug output goes to stderr and includes:
- Request method, URL, headers, and body preview
- Response status, headers, and body preview
- Transport errors (if any)

The command still executes normally and produces its regular output on stdout.

### Flag Precedence

If both `--dry-run` and `--debug` are set, `--dry-run` takes precedence and no network calls are made.

### Security

Sensitive information is automatically redacted in diagnostic output:
- **Headers**: `Authorization`, `Cookie`, `Set-Cookie`, `X-API-Key`, and other security headers show `[REDACTED]`
- **Body**: JSON fields named `password`, `secret`, `token`, `api_key`, `client_secret`, etc. show `[REDACTED]`

Diagnostic output should still be treated as potentially sensitive operational data.
<!-- End Diagnostics [diagnostics] -->

<!-- Placeholder for Future Speakeasy SDK Sections -->

# Development

## Maturity

This CLI is in beta, and there may be breaking changes between versions without a major version update. Therefore, we recommend pinning usage
to a specific package version. This way, you can install the same version each time without breaking changes unless you are intentionally
looking for the latest version.

## Contributions

While we value open-source contributions to this CLI, this library is generated programmatically. Any manual changes added to internal files will be overwritten on the next generation. 
We look forward to hearing your feedback. Feel free to open a PR or an issue with a proof of concept and we'll do our best to include it in a future release. 

### CLI Created by [Speakeasy](https://www.speakeasy.com/?utm_source=github-com/voiceflow/cli&utm_campaign=cli)
