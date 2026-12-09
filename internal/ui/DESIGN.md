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

- **Command output is inline.** One-shot commands print into the scrollback and
  leave it there. On Unix, bare `vf` owns a temporary welcome screen until the
  first command. It redraws the banner at the current dimensions, switches to
  a compact title/account when necessary, and always reserves room for input.
  Submitting a command restores the normal screen and continues inline. The
  full command explorer remains `vf explore`.
- **Width** follows the terminal, between 80 and 100 columns.
- **Boxes** have rounded corners (`╭╮╰╯`) in Subtle, with the title set into the
  top border: `╭─ Voiceflow CLI v0.2.349 ───╮`. The home banner is the one box
  with an Accent border, as in vfe's and Claude Code's welcome boxes.
- **Tables** have no outer box: a bold header row, two-space gutters, IDs in
  Accent, timestamps in Muted, empty cells as `—`.
- **Results** indent under the line that produced them:
  `⏺ Running test suite` then `  ⎿ 38 passed · 2 failed`.
- **Errors** say what happened, why, and the fix: a `✗` line, a `⎿` line with
  the cause, then the command that resolves it in Accent.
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

What bare `vf` shows at a terminal (`internal/cli/home.go`, drawn by
`ui.FittedBanner`), here at 80 columns. The live Unix welcome uses the alternate
screen so old padded rows cannot wrap into stretched artwork or stale
scrollback during resize. Windows retains its existing console presentation.
Off a terminal, in agent mode, or with
`TERM=dumb`, bare `vf` prints help, unchanged.

```
╭─ Voiceflow CLI v0.350.0 ─────────────────────────────────────────────────────╮
│                                                                              │
│              _           __ _                  Get started                   │
│  /\   /\___ (_) ___ ___ / _| | _____      __   vf workspace list             │
│  \ \ / / _ \| |/ __/ _ \ |_| |/ _ \ \ /\ / /     your workspaces             │
│   \ V / (_) | | (_|  __/  _| | (_) \ V  V /    vf explore                    │
│    \_/ \___/|_|\___\___|_| |_|\___/ \_/\_/       browse every command        │
│                                                vf docs search <topic>        │
│                                                  search the docs             │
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
  banner and the browser console). Signed out, a sign-in reminder follows it.
- **Right:** a Bold heading per section; commands in Accent, what they do in
  Muted. Signed out, "Get started" offers `vf auth login` and `vf auth signup`
  first.
- **Credential details** appear in `vf whoami`, rather than the signed-in
  landing banner. That command names the credential the next request would send, in the
  client's order: `--token`, `VF_TOKEN`, a browser session, then a token saved
  by `vf configure`. It reads only local state and calls no API, so the banner
  is instant and works offline.
- **Width:** two columns from 78 columns, so an 80-column terminal gets the
  full layout. Narrower, the sections stack under the sign-in line, and below
  49 columns the wordmark is clipped at its original scale. Below the box minimum, each row is clipped at the terminal edge. Tips share one command column when every
  tip fits on its row; otherwise each description drops under its command.

## Home prompt

Under the banner, when stdin is a terminal and `--no-interactive` is not set,
bare `vf` opens a prompt (`internal/prompt`, run by `internal/cli/home.go`). It
reads a line, runs it as a vf command with its output inline, and comes back,
like Claude Code's and vfe's prompts. Signed out, the placeholder suggests
`auth login`.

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

- **The box** is the banner's width with a Subtle border; the `❯` is Accent.
- **Caret** uses the native text input's blink clock. Editing makes it visible
  immediately and restarts the idle blink. The terminal's separate hardware
  cursor stays hidden so there is only one caret.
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
- **Keys:** Tab or Enter completes the word. Enter on a command that takes
  nothing more runs it (`vers` runs `version`); a group or a command with flags
  waits for the rest.
- **A group never runs bare**, since all it would do is print its help. Its
  name typed in full opens it like a partial name, and with its commands in the
  menu, Enter takes the one the `❯` is on. A command's flags in the menu do not
  stop Enter running the command; they wait for Tab. With the menu hidden (Esc),
  Enter runs the line as typed.
- **More keys:** ↑↓ move through the menu or, with no menu, through
  history; Esc hides the menu; Ctrl-C clears the line, and twice on an empty
  line exits, as does Ctrl-D or `exit`. `clear` clears the screen and saved
  output, so expanding a short terminal cannot reveal an older banner.
  Command history is retained. A leading
  `vf` is ignored.
- **Resize:** the inline renderer parks at its first row between paints, with
  each frame narrower and shorter than the terminal. It disables autowrap only
  while painting editable UI, so stale-width writes clip instead of wrapping.
  A resize erases from the cursor anchor, without predicting old row counts or
  erasing command history. The current size is measured before every paint.
  Tiny viewports show a compact input; expanding restores its draft and menu.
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
- **The welcome is printed once in normal scrollback.** Suggestions never
  replace it with a smaller layout. Only the editable prompt is redrawn.
  Commands do not switch terminal buffers; `vf explore` still owns its full-screen UI.
- **Session integration:** opt-in `VF_PROMPT_SOCKET` names a private local Unix
  socket. Explorer submits through the active native model, preserving the same
  process and history. A nonempty draft returns `draft`; command execution
  returns `busy`. Requests never inject terminal control keys or interrupt work.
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
