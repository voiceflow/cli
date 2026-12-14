# Golden files from the Node scripts

Everything named `expected` here was written by the Node scripts `vf sync`
replaces, from creator-app `apps/realtime/src/vcs/github/repository-template/scripts`
at commit `0e702a4154` (branch `ben/cor-15525`), with `yaml` 2.9.0. The tests
check that `vf sync` writes the same bytes.

- `export/response.json` is an export response, served to `vfa-export.mjs`
  by a local server. `export/expected/` is what the script wrote.
- `documents/export.expected.json` is
  `vfa-documents.mjs voiceflow --name "VFA apply main abc1234"` run on that
  export, committed to a Git repository.
- `documents/edge/` is a VFA folder of edge cases. With it committed, a
  `.gitignore` naming `edge/ignored.yaml` (a copy of `edge/.vfa/ignored.yaml`)
  and `untracked.yaml` added to `edge/` uncommitted,
  `documents/edge.worktree.expected.json` is `vfa-documents.mjs edge` and
  `documents/edge.head.expected.json` is `vfa-documents.mjs edge --ref HEAD`.

To regenerate, run the scripts the same way and copy their output here.
