#!/usr/bin/env bash
# Checks that regenerating the CLI with Speakeasy keeps every hand edit in
# place. CI runs it on every pull request; run it locally the same way.
#
# Most of this repository is generated, and hand edits to generated files are
# carried across regenerations as Speakeasy persistent edits: a three-way
# merge of the last generated file, the committed file and the new generated
# file. An edit on a line the generator never changes merges cleanly. An edit
# on a line it does change (a group's help text, the root's version line, the
# spot where new commands are added) conflicts, and creator-app's update_cli
# job, which regenerates and pushes to master unattended, has no one to
# resolve it. See CONTRIBUTING.md.
#
#   scripts/regen-check.sh clean   Regenerate from the spec this branch was
#                                  last generated from, with this branch's
#                                  overlays and a new version. Fails on a
#                                  conflict, or on any change besides the
#                                  .speakeasy/ bookkeeping, so the generated
#                                  files and the overlays agree.
#   scripts/regen-check.sh probe   Regenerate with a throwaway overlay that
#                                  changes the root's and every group's help
#                                  text and adds a command to every group:
#                                  what the next API change can do. Fails on a
#                                  conflict, or if the result doesn't build or pass
#                                  its tests.
#
# Both start from a clean working tree and leave it as they found it.
# speakeasy (the version pinned in .speakeasy/workflow.yaml) must be on PATH,
# with SPEAKEASY_API_KEY set or 'speakeasy auth login' done.
#
# The input spec is .speakeasy/out.openapi.yaml, the spec the committed code
# was generated from, so the check is deterministic and needs no access to
# creator-app. Applying the overlays to it again changes nothing they already
# changed. It can't see an overlay action being removed: the spec it starts
# from already has that action applied.

set -euo pipefail

mode=${1:-}
case "$mode" in
  clean | probe) ;;
  *)
    echo "usage: $0 clean|probe" >&2
    exit 2
    ;;
esac

cd "$(git rev-parse --show-toplevel)"

if [ -n "$(git status --porcelain)" ]; then
  echo "regen-check: the working tree has changes; commit or stash them first" >&2
  exit 2
fi
# Both are gitignored, so a clean status doesn't mean they're absent, and the
# cleanup below deletes them.
for scratch in openapi.stable.json .speakeasy/temp; do
  if [ -e "$scratch" ]; then
    echo "regen-check: $scratch exists, and this check would overwrite and delete it; move it first" >&2
    exit 2
  fi
done

# The tree was clean, so anything untracked now came from this run.
restore() {
  git checkout -q -- .
  git clean -qfd
  rm -rf openapi.stable.json .speakeasy/temp
}
trap restore EXIT

# The three-way merge needs the last generation's output, which Speakeasy
# keeps in a ref named for the generation. A shallow clone doesn't have it.
gen_id=$(awk '/^persistentEdits:/ { p = 1 } p && /generation_id:/ { print $2; exit }' .speakeasy/gen.lock)
if ! git rev-parse -q --verify "refs/speakeasy/gen/$gen_id" > /dev/null; then
  git fetch -q --no-tags --depth=1 origin "+refs/speakeasy/gen/$gen_id:refs/speakeasy/gen/$gen_id"
fi

cp .speakeasy/out.openapi.yaml openapi.stable.json

if [ "$mode" = probe ]; then
  # Every group, including the parents that only hold subgroups (billing,
  # analytics), gets a command, and the root and every group new help text.
  # Speakeasy writes the group quoted or bare, depending on the spec it read.
  groups=$(grep -oE 'x-speakeasy-group: "?[a-z.-]+' .speakeasy/out.openapi.yaml | tr -d '"' | awk '{
    n = split($2, part, ".")
    name = ""
    for (i = 1; i <= n; i++) { name = name (i > 1 ? "." : "") part[i]; print name }
  }' | sort -u)
  probe=.speakeasy/temp/regen-probe.yaml
  mkdir -p .speakeasy/temp
  {
    echo 'overlay: 1.0.0'
    echo 'info: { title: regen-check probe, version: 1.0.0 }'
    echo 'actions:'
    echo '  - target: $.info'
    echo '    update: { title: Regen probe, description: Regen probe root help }'
    echo '  - target: $.tags[*]'
    echo '    update: { description: Regen probe group help }'
    echo '  - target: $.paths'
    echo '    update:'
    for g in $groups; do
      id=$(echo "$g" | tr '.-' '__')
      echo "      /regen-probe/$g:"
      echo '        get:'
      echo "          operationId: RegenProbe_$id"
      echo "          x-speakeasy-group: $g"
      echo '          x-speakeasy-name-override: regenProbe'
      echo '          summary: Regen probe'
      echo "          responses: { '200': { description: OK } }"
    done
  } > "$probe"
  # Last, so no overlay of ours puts the help text back. A source with no
  # overlays yet gets an overlays list; without one the probe would sit under
  # inputs, and Speakeasy would merge it in as a second spec.
  awk -v probe="./$probe" '
    /^        overlays:/ { has_overlays = 1 }
    /^        transformations:/ && !done {
      if (!has_overlays) print "        overlays:"
      print "            - location: " probe
      done = 1
    }
    { print }
    END { if (!done) exit 1 }' .speakeasy/workflow.yaml > .speakeasy/temp/workflow.yaml
  mv .speakeasy/temp/workflow.yaml .speakeasy/workflow.yaml
fi

# The probe uses a version no regeneration has used, so every line that
# carries the version changes, as it does on each regeneration on master. The
# clean run keeps the version: its output may be committed, and Speakeasy's
# record of it becomes the base the next regeneration merges against.
version=$(awk '/^cli:/ { p = 1 } p && /^  version:/ { print $2; exit }' .speakeasy/gen.yaml)
if [ "$mode" = probe ]; then
  versioning=(--set-version "$version-regencheck")
else
  versioning=(--skip-versioning)
fi

status=0
speakeasy run --skip-upload-spec --skip-compile "${versioning[@]}" --output console || status=$?

# What regeneration wrote, for CI to keep as an artifact (REGEN_PATCH). Apply
# it with 'git apply' to commit the regenerated files without running
# Speakeasy yourself.
if [ -n "${REGEN_PATCH:-}" ]; then
  git add -A
  git diff --cached --binary -- . ':!openapi.stable.json' > "$REGEN_PATCH"
  git reset -q
fi

# The patch's gen.lock names a new generation, which Speakeasy keeps as a
# local ref: the base the next regeneration merges against. A committed
# gen.lock must name a ref the next regeneration can fetch, even when the
# patch changes nothing but .speakeasy/, so CI pushes the ref
# (REGEN_PUSH_REF=1) whenever the generation changes, conflicts or not.
# Commit the patch with its conflicts resolved to the generated side.
new_id=$(awk '/^persistentEdits:/ { p = 1 } p && /generation_id:/ { print $2; exit }' .speakeasy/gen.lock)
if [ "$mode" = clean ] && [ "${REGEN_PUSH_REF:-}" = 1 ] &&
  [ "$new_id" != "$gen_id" ] && git rev-parse -q --verify "refs/speakeasy/gen/$new_id" > /dev/null; then
  git push -q origin "refs/speakeasy/gen/$new_id:refs/speakeasy/gen/$new_id"
  echo "regen-check: pushed refs/speakeasy/gen/$new_id, which the patch's gen.lock names"
fi

conflicts=$(git grep -lE '^(<<<<<<<|>>>>>>>) ' || true)
untracked=$(git ls-files -o --exclude-standard)
if [ -n "$untracked" ]; then
  conflicts="$conflicts$(grep -lE '^(<<<<<<<|>>>>>>>) ' $untracked || true)"
fi
if [ -n "$conflicts" ]; then
  echo "::error::Regeneration conflicts with hand edits in these files:"
  echo "$conflicts"
  for f in $conflicts; do
    echo "--- $f"
    grep -nE -A12 '^<<<<<<< ' "$f" | head -40
  done
  echo
  echo "Move the edit off the generated line: help text into .speakeasy/overlays/help-text.yaml,"
  echo "behaviour into a hand-written file. See CONTRIBUTING.md."
  exit 1
fi
if [ "$status" -ne 0 ]; then
  echo "::error::speakeasy run failed (exit $status)"
  exit 1
fi

if [ "$mode" = probe ]; then
  # Tested here, before the trap puts the checkout back: a regeneration that
  # drops a hand edit can still compile.
  go build ./...
  go test ./...
  echo "regen-check probe: new commands and help text in every group regenerate without conflicts"
  exit 0
fi

changed=$(git status --porcelain -- . ':!.speakeasy/gen.lock' ':!.speakeasy/gen.yaml' \
  ':!.speakeasy/workflow.lock' ':!.speakeasy/out.openapi.yaml' ':!openapi.stable.json')
if [ -n "$changed" ]; then
  echo "::error::Regenerating changes files it shouldn't. The committed code doesn't match what"
  echo "the generator writes from the spec and the overlays:"
  echo "$changed"
  git --no-pager diff --stat -- . ':!.speakeasy'
  git --no-pager diff -- . ':!.speakeasy' | head -200
  echo
  echo "If you changed an overlay, regenerate and commit the result. If you edited a generated"
  echo "line by hand, move the edit (see CONTRIBUTING.md)."
  exit 1
fi
echo "regen-check clean: regeneration changes nothing outside .speakeasy/"
