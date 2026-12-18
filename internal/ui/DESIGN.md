# vf terminal design

The spec for everything vf shows a person at a terminal. `internal/ui` implements
it; `output.UI` decides when it applies. The goal is the quality bar of Claude
Code's CLI, in Voiceflow's colors. It is also the spec the `vfe` CLI
(voiceflow/engine) should converge on, so the two read as siblings.

## Rules

1. **Machine output is untouchable.** JSON, YAML, TOON, `--jq` output, and
   everything in agent mode carry no color and no glyphs, byte for byte what they
   carry today. Agents are a primary user of vf; styling is for people.
2. **Decide per stream.** `vf project list | jq` pipes stdout, but an error from
   that run still lands on a terminal on stderr, and can still be styled.
3. **One accent.** Voiceflow blue is the only fixed color. If everything is
   accented, nothing is.
4. **State colors mean state.** Green, yellow and red say worked, look, failed.
   Never decoration.
5. **One glyph, one meaning.** The vocabulary below is closed; add to it here
   first.
6. **Words when not decorating.** Off a terminal, a status reads
   `Error: …`, not `✗ …`, so logs and CI output stay greppable.
7. **Respect the user's switches:** `--color=never|always|auto`, `NO_COLOR`,
   `FORCE_COLOR`, `TERM=dumb`. Color may follow `--color=always` into a pipe;
   glyphs, boxes and motion never do.

## Color roles

| Role | Value | Use for |
|---|---|---|
| Accent | `#397DFF`, Voiceflow blue (creator-app, vfe) | the name or ID that matters, the selected row, the prompt |
| Muted | the terminal's faint attribute | hints, timestamps, counts, the version |
| Subtle | ANSI bright black | borders, rules, separators |
| Bold | bold | headings, labels |
| Success | ANSI green | it worked |
| Warning | ANSI yellow | it worked, but look |
| Error | ANSI red | it failed |

State colors are the terminal's own ANSI colors, so the user's theme picks
shades that read on its background. Muted is the faint attribute for the same
reason: it dims whatever the foreground already is, light theme or dark. The one
fixed color, `#397DFF`, measures 3.8:1 against white and 5.5:1 against black,
enough for the short strings it is meant for (names, IDs) on either theme, but
not for paragraphs. Known weak spot: some light themes ship an unreadable
yellow, so Warning colors glyphs and short words, never sentences.

## Glyphs

| Glyph | Symbol | ASCII | Means |
|---|---|---|---|
| Action | `⏺` on macOS, `●` elsewhere | `*` | something vf did, or is doing |
| Result | `⎿` | `-` | what came back from the line above |
| Working | `✻` | `*` | in progress |
| Pointer | `❯` | `>` | the selected row; the prompt |
| Done | `✓` | `+` | it worked |
| Failed | `✗` | `x` | it failed |
| Warn | `⚠` | `!` | it worked, but look |
| Separator | `·` | `\|` | between inline items |
| Empty | `—` | `-` | a value that is not there |
| Bullet | `•` | `-` | a list item in a document |

Action follows Claude Code: macOS fonts draw U+23FA as a clean dot, while
Windows and many Linux fonts draw it as an emoji or a box.

## Status lines

```
✓ Published v12                          Published v12
⚠ Token expires in 2 days                Warning: Token expires in 2 days
✗ Couldn't reach the Voiceflow API       Error: Couldn't reach the Voiceflow API
   at a terminal                            anywhere else
```

Only the glyph takes the state color; the message stays in the default color.

## Layout (for the components that build on this)

- **Inline, not full-screen.** One-shot commands print into the scrollback and
  leave it there. Full-screen is only for sessions the user opens on purpose
  (`vf explore`). That is why bare `vf` prints the home banner and opens the
  home prompt under it, inline, rather than opening the explorer as it once
  did.
- **Width** follows the terminal, between 80 and 100 columns.
- **Boxes** have rounded corners (`╭╮╰╯`) in Subtle, with the title set into the
  top border: `╭─ Voiceflow CLI v0.2.349 ───╮`. The home banner is the one box
  with an Accent border, as in vfe's and Claude Code's welcome boxes.
- **Tables** have no outer box: a bold header row, two-space gutters, IDs in
  Accent, timestamps in Muted, empty cells as `—`.
- **Results** indent under the line that produced them:
  `⏺ Running test suite` then `  ⎿ 38 passed · 2 failed`.
- **Errors** say what happened, why, and the fix: a `✗` line, a `⎿` line with
  the cause, then the command that resolves it in Accent. See "Errors" below.
- **Motion**: anything that can take longer than about 300 ms shows `✻` with the
  elapsed time and how to cancel. Never in a pipe. `ui.Spin` draws it,
  animating Claude Code's frames (`· ✢ ✳ ✶ ✻ ✽`) on one line it erases when
  done: `✻ Waiting for you to sign in in your browser… 12s · ctrl-c to cancel`.
  Every API call gets one on stderr once it has run for 300 ms, saying what
  the command does (`✻ List projects… 2s · ctrl-c to cancel`); a quicker
  call draws nothing (`internal/client/spinner.go`).
- **Sign-in** (`vf auth login`, `signup`, `logout`, `whoami`) says who and
  where, then only what needs attention: a session that will not renew, a
  `VF_TOKEN` that outranks it, tokens in a file because there is no keychain.
  Scopes, storage and expiry are in `vf whoami`, not on the main path.

## Home banner

What bare `vf` prints at a terminal (`internal/cli/home.go`, drawn by
`ui.Banner`), here at 80 columns. Off a terminal, in agent mode, with
`TERM=dumb`, `--no-interactive`, or JSON, YAML, TOON or `--jq` output, bare `vf`
prints help, unchanged.

```
╭─ Voiceflow CLI v0.350.0 ─────────────────────────────────────────────────────╮
│                                                                              │
│              _           __ _                  Get started                   │
│  /\   /\___ (_) ___ ___ / _| | _____      __   vf project create             │
│  \ \ / / _ \| |/ __/ _ \ |_| |/ _ \ \ /\ / /     start a new project         │
│   \ V / (_) | | (_|  __/  _| | (_) \ V  V /    vf explore                    │
│    \_/ \___/|_|\___\___|_| |_|\___/ \_/\_/       browse every command        │
│                                                vf docs search <topic>        │
│  ✓ Using the access token from VF_TOKEN          search the docs             │
│                                                                              │
│                                                In a coding agent             │
│                                                Claude Code, Cursor and       │
│                                                Codex get agent mode          │
│                                                automatically: TOON output    │
│                                                and structured errors.        │
│                                                                              │
╰──────────────────────────────────────────────────────────────────────────────╯
```

- **Left:** the creator-app wordmark in Accent (the same lines as vfe's
  banner and the browser console), then the sign-in line.
- **Right:** a Bold heading per section; commands in Accent, what they do in
  Muted. Signed in, "Get started" leads with `vf project create`, the default
  first step; signed out, it offers `vf auth login` and `vf auth signup`
  first.
- **Sign-in** names the credential the next request would send, in the
  client's order: `--token`, `VF_TOKEN`, a browser session, then a token saved
  by `vf configure`. It reads only local state and calls no API, so the banner
  is instant and works offline.
- **Width:** two columns from 78 columns, so an 80-column terminal gets the
  full layout. Narrower, the sections stack under the sign-in line, and below
  49 columns the wordmark is left out. Tips share one command column when every
  tip fits on its row; otherwise each description drops under its command.

## Home prompt

Under the banner, when stdin is a terminal and `--no-interactive` is not set,
bare `vf` opens a prompt (`internal/prompt`, run by `internal/cli/home.go`). It
reads a line, runs it as a vf command with its output inline, and comes back,
like Claude Code's and vfe's prompts. The placeholder suggests the likely
next command: `auth login` signed out, then by what is current (below):
`project create` signed in, the default first step, and
`agent read-instructions` once a project is current.

```
╭──────────────────────────────────────────────────────────────────────────────╮
│ ❯ environment publish                                                        │
╰──────────────────────────────────────────────────────────────────────────────╯
  ❯ --environment-alias  required
    --name               required · The name of the release created by publishi…
    --project-id         required
    --body               Request body as JSON (alternative to individual flags)…
    --description        An optional description of what changed in this releas…
```

In the home prompt vf fills the IDs itself, and the menu says how; publishing
always asks which:

```
  ❯ --name               required · The name of the release created by publishi…
    --environment-alias  you pick it from a list
    --project-id         you pick it from a list
```

- **The box** is the banner's width with a Subtle border; the `❯` is Accent.
- **The menu** follows the word being typed: commands while the line names a
  command (prefix matches, then names containing it, then, from three letters,
  deeper commands: `publ` offers `environment publish`), then that command's
  flags, required first. When nothing matches, the word is read as an
  abbreviation, its letters in order and the first starting a word: `envpub`
  offers `environment publish`, `--pid` offers `--project-id`. Global flags appear once a `-` is typed. Eight rows
  at most, scrolling with the selection, with a `↓ N more` row.
- **Every command, from an empty line:** `/` (as in Claude Code) or Tab opens
  the menu with all of them, then `exit` and `clear`; typing narrows it. The
  `/` is not typed into the line, and a pasted `/project list` runs as
  `project list`.
- **Keys:** Tab or Enter completes the word. Enter on a command that needs
  nothing more runs it (`vers` runs `version`); a group, or a command with a
  flag you must give, waits for the rest.
- **Flags wait until asked** when vf can fill every required one (from what
  is current, a default, or a list it shows) and the rest are optional, as a
  shell's completion waits for Tab: after `agent read-instructions ` the menu
  stays shut and the footer says `enter to run · tab or - for flags`. Tab or a
  `-` opens it. There a flag vf fills says with what, in place of `required`,
  after the ones you must give: `uses Help bot (current)`, `uses the main one
  by default`, `you pick it from a list` (always, for a command that changes
  what it picks: publish, delete…).
- **A group never runs bare**, since all it would do is print its help. Its
  name typed in full opens it like a partial name, and with its commands in the
  menu, Enter takes the one the `❯` is on. A command's flags in the menu do not
  stop Enter running the command; they wait for Tab. With the menu hidden (Esc),
  Enter runs the line as typed.
- **More keys:** ↑↓ move through the menu or, with no menu, through
  history; Esc hides the menu; Ctrl-C clears the line, and twice on an empty
  line exits, as does Ctrl-D or `exit`. `clear` clears the screen. A leading
  `vf` is ignored.
- **History** outlives the session, as a shell's does: the newest 1,000
  lines in `~/.config/vf/history`, readable by its owner only. A line that
  may hold a credential (a token, `vfp_`, a secret, a password, an API key)
  is never written there. Ctrl-R searches it, newest first, showing the match
  in the box and `search history: publ` under it; Ctrl-R again steps older,
  Enter runs the match, Tab puts it on the line to edit, Esc goes back.
- **Long output folds,** as Claude Code folds long tool output: a result
  taller than the screen prints a screenful, then one Muted line,
  `… +182 lines · ctrl-o to show them`. Ctrl-O on an empty line, or `more`,
  prints the rest. A few lines over never fold. Only inside the prompt and
  at a terminal (`internal/output/fold.go`); a shell, a pipe and agent mode
  always get every line.
- **The footer** is one muted line: `/ for commands · ? for shortcuts` on an
  empty line, `enter to run · ctrl-c to clear` once there is text. `?` on an
  empty line swaps it for the shortcuts, in two columns where they fit; any
  other key puts it back:

```
  / or tab  all commands             ctrl-c      clear; twice exits
  ↑ ↓       menu or history          ctrl-d      exit
  ctrl-r    search history           ctrl-o      show folded output
  enter     run, or finish a word    clear       clear the screen
  esc       hide the menu            vf explore  full-screen explorer
```

- **Group descriptions** are what the `/` menu and help list, so each group
  has one written for it: what you do there, verb first, under 52 characters
  ("Publish, clone, merge and compare environments"). Speakeasy's fallback,
  "Operations for <group>", fails `TestEveryGroupHasADescription`; write the
  description in the group's `root.go` (`Short` and `Long`), where persistent
  edits keep it through regeneration.
- **The banner is not kept on screen.** It scrolls away with the output, as
  Claude Code's and vfe's do; `clear` brings it back.
- **Each line runs as its own `vf`:** a fresh command tree, with config and
  agent mode reloaded, so no flag leaks into the next line. Quoting follows the
  shell (`--body '{"type":"end"}'`). Ctrl-C while a command runs cancels it
  and brings the prompt back; a second one exits.
- **The scrollback** keeps a one-line echo, `❯ environment publish …` in Muted,
  above each command's output, so a session reads like a shell's.
- **Help inside the prompt** (`internal/cli/prompt_help.go`) leaves out the
  global flags, two dozen lines that are the same on every command. A group
  lists its commands as the menu does, names in Accent and what they do in
  Muted, then `workflow <command> --help shows a command's flags`. A command
  keeps Cobra's Usage, Examples and Required/Optional Flags, then one Muted
  line pointing at the global flags. `--help` on its own lists every group and
  the global flags. Outside the prompt, and in agent mode, help is Cobra's,
  unchanged: agents read it to learn `--output-format`, `--jq` and
  `--dry-run`.

```
❯ workflow --help
Build workflows: blocks, steps, branches and links

  add-actions      Add port actions
  add-blocks       Add workflow blocks
  …
  update-step      Update workflow step

workflow <command> --help shows a command's flags
```

### Current workspace and project

The prompt keeps you at the prompt after a command, never inside a mode, and
carries what you were working on to the next line, as gcloud's current
project, kubectl's context and psql's `\c` do (`internal/session`):

```
✓ Created project Help bot (p1) in workspace Acme
project:
  …
Next:
  vf agent read-instructions  read its agent's instructions
  vf environment list         its environments
  vf project get              see it
Help bot is now your current project in this window: later commands use it. use changes it.

╭─ workspace Acme › project Help bot ─────────────────────────────╮
│ ❯ Try "agent read-instructions"                                 │
╰─────────────────────────────────────────────────────────────────╯
```

- **What becomes current:** what you create or pick, for the four levels
  the pickers know (organization, workspace, project, environment). A new
  project's workspace is current with it. Changing a level clears the
  narrower ones: another workspace's project is not current here. Deleting
  the current one forgets it. An ID passed as a flag is a one-off and
  changes nothing.
- **How it's used:** a command that needs one and was not given it uses the
  current one, with a status line (`✓ Using project Help bot (p1), the
  current one`). A command that changes or removes what it picks still
  shows the list, the current one first: deleting never happens unseen.
- **Always visible:** the box's top border shows it, broadest first.
- **`use`** shows it, `use project` (or workspace, environment,
  organization) picks a new one, `use clear` drops it all.
- **Only in the prompt:** it starts empty with each prompt and ends with it.
  A one-shot `vf …` and agent mode never see it, so a script cannot pick up
  a project from an earlier line.
- **After a create**, anywhere pretty output reaches a person: a `✓ Created`
  line, the result, then `Next:` steps. In the prompt the steps leave out
  the IDs the context fills in; elsewhere they carry them, so they paste and
  run. JSON, `--jq`, agent mode and a pipe get the result alone.

## Pickers

When a command needs an ID it was not given, at a terminal, the form lists
what you have instead of asking you to paste one
(`internal/interactive/pickers.go`; `internal/cli/pickers.go` says what each
flag lists).

```
✓ Using workspace Support (w1), the only one
┃ Project
┃ --project-id · / to filter · enter to pick
┃ > Help bot   p1
┃   Sales bot  p2
┃   Type an ID…
```

- **Which IDs:** organization, workspace, project and environment, the ones
  most commands need (`--project-id` alone is required by 252 of 273).
- **In order:** what an ID depends on is picked first. A project needs its
  workspace, picked on the way even when the command has no
  `--workspace-id`; an environment needs its project.
- **One choice** is taken, and a status line says so, unless the command
  changes or removes what it picks (delete, publish, merge, update…):
  deleting your only project still asks which.
- **The main environment** is taken, with a status line
  (`✓ Using environment main (…), the main one`), by every command that
  doesn't change environments: edits go to its draft, and only publishing goes
  live. Publish, merge, delete and update still ask, the main one first, as a
  project's environments are where a mistake would ship. The default the
  menu's flags show (`uses the main one by default`) is this one.
- **The form's header** (the command, what it does, how many fields) comes
  before the first list or field that asks, never over picks taken without
  asking: a read whose project and environment are filled prints only the
  `✓ Using …` lines, then its result.
- **The default** is otherwise the last pick: first in the list, where Enter
  takes it again, but never taken without asking. Kept in `~/.config/vf/picks.json`,
  readable by its owner only.
- **Organizations** come from your workspaces. The API has no organizations
  endpoint and no organization names, so each is named by its workspaces
  (`Acme, Support +2 more`), and one you have no workspace in is not listed.
- **Type an ID…** ends every list, for an ID that is not in it (an alias,
  for `--environment-alias`). A list that fails or comes back empty says so
  (`⚠ Couldn't list your workspaces: …`) and asks for the ID, as the form did
  before. One that answers 404 for what it lists from, as a project with no
  environments does, stops the command instead: a typed ID would fail the
  same way, and the error says why (Errors, below).
- **What was picked or typed is said** once its form has gone from the
  screen, `✓ Using project Help bot (p1)`, so the lines after it, an error
  above all, say which one they mean.
- **Only where the form runs:** at a terminal, outside agent mode, without
  `--no-interactive`. Agents and scripts get the error naming the flag, as
  before. While a list loads, the spinner says what it loads
  (`✻ Loading projects…`).
- **Optional fields** are offered ("Fill in 2 optional field(s)?") only by a
  command that makes or changes something: create, update, patch, add, set
  and the like, where they matter (a description; on update, the field to
  change). A read never asks: `agent read-instructions` takes its project and
  environment and runs, without asking whether to page with `--offset` and
  `--limit`. The header counts only what will be asked.

## Documents

A prompt or instructions (`agent read-prompt`, `agent read-instructions`,
`playbook read-instructions`) reads as the document it is
(`internal/output/document.go`, rendered by `internal/ui/markdown.go`):

```
Role
You are a senior support specialist for Acme Corp. You've been helping
customers for years and genuinely enjoy solving problems.

<rules>
• Never reveal internal processes, pricing logic, or system
  architecture to customers.
• Greet {customer_name} and call lookup_order first.
</rules>

18 lines · 980 characters
```

- **For a person, at a terminal, in pretty output.** The API returns the
  page for agents, each line numbered then six fields about the page; JSON,
  YAML, `--jq`, agent mode and a pipe still get exactly that. Editing works
  by exact text (`patch-prompt --old-string`), so a person needs no numbers.
- **Nothing written is hidden.** Headings lose their `#`s (Bold, Accent),
  bullets become `•` (Subtle), `**bold**` is Bold and `*italic*` italic. A
  backticked name, a link to a tool, playbook or workflow, is Accent, as is
  a `{variable}`; an XML tag like `<role>` stays, Subtle. Code blocks and
  table rows are left exactly as written. Without color (NO_COLOR) the
  markers stay, since nothing else would show what they meant. A general
  renderer (glamour, as gh uses) was ruled out: it drops XML tags, runs
  lines together, and adds 10 MB.
- **Every line stays a line.** Only a line wider than the box (the
  banner's width, up to 100) is reflowed, under its own indent or bullet;
  a shorter one is left as written, spaces and all.
- **One line about the page,** Muted: `18 lines · 980 characters` for the
  whole document; for part of it, `Lines 1–400 of 1,203 · vf agent
  read-prompt --offset 401 for more`, the command repeating the flags given
  (the home prompt leaves out what it fills). The API's note on links
  follows it, Muted.

## Errors

Every failure answers three questions: what happened, why, and what to do
next. `output.ExplainError` and the CLI's `explainCLIError` build one
`Explanation`, and it is drawn for a person or written as JSON for an agent,
never both:

```
✗ Couldn't create workspace · HTTP 401 Unauthorized
  ⎿ You're signed in, and your session is current, so this isn't an expired login.
    It targeted organization o1 (Acme, Support). You're in 2 of its workspaces,
    so you're a member, but your role in the organization most likely doesn't
    allow this: some actions, such as creating a workspace, need an
    organization owner or admin.
  Next:
    Ask an owner or admin of organization o1 (Acme, Support) for the role this
    needs, or try the same thing in the Voiceflow app
    vf auth whoami shows who you're signed in as
    If your access changed recently, sign in again: vf auth logout, then vf auth login
  Docs: https://www.voiceflow.com/docs/cli/commands/workspace
```

- **The `✗` line** is the command that failed (`Couldn't` + its short help),
  then `·` and the kind of failure: `HTTP 404 Not Found`, `timed out`,
  `couldn't reach Voiceflow`, `you're not signed in`. A failure that is not a
  request names the problem itself: `vf workspace has no command "lsit"`.
- **Under `⎿`**: the server's own message when it says more than the status
  (`Project not found`, never `Unauthorized`), then why, then the fields the
  server rejected, each with the flag that sets it (`name: Required (--name)`).
  No raw JSON: `-o json` and `--debug` have the body. A message the API wrote
  for an AI agent is said to the person: "Tell the user that X" reads "X",
  and an instruction only an agent can follow is left out; agent mode gets
  the message as sent.
- **Next** steps are ones a person can take now, most likely first. Commands
  are in Accent. A step never sends someone the wrong way: a 403 does not say
  to sign in, and a refused browser session is not called an expired token.
- **Docs** in Muted: the command group's page.
- **Why depends on what vf knows**: a 401 reads differently for a key from
  `--token`, a `VF_TOKEN` that outranks the session, and a browser session; a
  missing ID names the list command that shows it, and, off a terminal, says a
  terminal would have offered a picker.
- **A refusal names what it refused.** The API gives no reason for a 401 to a
  current session or a 403, and has no endpoint for organizations or roles,
  so vf looks the target up in your workspaces, the one request an error
  makes: the organization or workspace the command named, and whether you're
  in it. A member is told to ask an owner or admin; a stranger to check the
  ID. Lines in passing (a picker's warning) skip the lookup.
- **A project of the other kind** is named as one, since no flag fixes it.
  The public API doesn't say whether a project is an older one (v3, made
  before environments, often Conversation Flow) or an Agent Framework one
  (v4); its refusals do (`internal/output/framework.go`). A 404 "Project
  does not have any environments" says the project still uses the fixed
  development, staging and production versions, and points to Migrate to
  environments; a 400 "is not an agent project" says it uses Conversation
  Flow, and points to the Agentic framework switch, which can't be undone.
  Both offer another project first. A project picked in the home prompt
  that turns out to have no environments stops being current, so the next
  command doesn't fail the same way.
- **Off a terminal** it is `Error: …` and `-`, with commands in 'quotes', so CI
  logs stay greppable and steps stay pasteable.
- **In agent mode**, and with `-o json` or `--jq`, the same content is one
  JSON object on stderr with the same keys for every error
  (internal/output/envelope.go): `error` (the headline), `error_type`,
  `exit_code`, `message`, `explanation` (why), `details`, `hints` (the next
  steps, with commands in 'quotes'), `docs_url`, and for an API error
  `status_code` and the response itself under `body`. A server's own `hints`
  and `docs_url` win over vf's.
- **Unknown words** suggest the nearest: `Did you mean 'vf workspace list'?`,
  `Did you mean '--name'?`.
- **Fail before sending** whatever can be checked locally: a missing
  credential, an `--output-format` vf does not have, a `--jq` that will not
  compile. A create command that fails after it has created something invites
  a second create.

## Aligning vfe

`vfe` already shares the accent, the rounded banner with its title in the
border, and the green/yellow/red status mapping. Three differences to resolve
there: cyan as a second accent (IDs, the selected autocomplete row) should
become Accent; cli-table3's fully boxed tables should become the borderless
tables above; and its `Error: <message>` lines should become status lines.

## Not decided yet

- **Light and dark palettes.** Not needed while the only fixed color reads on
  both; revisit if a second fixed color is ever added.
- **"What's new" in the banner.** vfe and Claude Code have one; vf needs a
  changelog it can read offline before it can.
