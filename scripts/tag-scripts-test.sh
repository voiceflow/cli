#!/usr/bin/env bash
# Tests next-tag.sh and version-tags-on.sh, the two halves of tag.yaml's
# rule that a commit with a version tag never gets another one. CI runs it;
# run it locally the same way. It needs nothing but git: each case builds a
# scratch repository, and version-tags-on.sh gets a stub gh on its PATH.
#
#   scripts/tag-scripts-test.sh

set -euo pipefail

scripts=$(cd "$(dirname "$0")" && pwd)
scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT
failures=0

# Checks that running "$@" prints exactly $want on stdout.
expect() {
  local name=$1 want=$2 got
  shift 2
  got=$("$@" 2>/dev/null)
  if [ "$got" = "$want" ]; then
    echo "ok   $name"
  else
    echo "FAIL $name: want '$want', got '$got'"
    failures=$((failures + 1))
  fi
}

# A fresh repository with commits c1..c$1 in a line.
repo() {
  local dir
  dir=$(mktemp -d "$scratch/repo.XXXX")
  cd "$dir"
  git init -q
  for i in $(seq 1 "$1"); do
    git -c user.name=t -c user.email=t@t commit -q --allow-empty -m "c$i"
  done
}

next() { "$scripts/next-tag.sh" "$@"; }

repo 1
expect "no tags yet: start at v0.1.0" v0.1.0 next

repo 2
git tag v0.10.0 HEAD~1
expect "bumps the latest stable tag's minor version" v0.11.0 next

repo 2
git tag v0.10.0 HEAD~1
git tag v0.11.0 HEAD
expect "skips a commit with a stable tag" "" next

repo 2
git tag v0.10.0 HEAD~1
git tag v0.11.0-rc.1 HEAD
expect "skips a commit with an -rc. tag" "" next

repo 2
git tag v0.10.0 HEAD~1
git tag v0.11.0-pr.5.1.1 HEAD
expect "tags a commit whose only tag is -pr." v0.11.0 next

repo 3
git tag v0.10.0 HEAD~2
git tag v0.11.0-rc.1 HEAD~1
git tag v0.255.0-pr.31.1.1 HEAD~1
expect "ignores -rc. and -pr. tags as the base" v0.11.0 next

# The rerun after a computed tag turned up on another commit: update_cli's
# commit landed on top of this one and took the tag, so this one is released.
repo 3
git tag v0.10.0 HEAD~2
git tag v0.11.0 HEAD
expect "skips a commit released by a later commit's tag" "" next HEAD~1

# The same rerun when the tag landed on an older commit: this one still has
# no version, so it gets the next one.
repo 3
git tag v0.10.0 HEAD~2
git tag v0.11.0 HEAD~1
expect "tags past a tag that landed on an older commit" v0.12.0 next HEAD

# version-tags-on.sh against a stub gh that serves the refs below.
stub=$scratch/bin
mkdir -p "$stub"
cat > "$stub/gh" <<'EOF'
#!/usr/bin/env bash
# Answers only the two calls version-tags-on.sh makes, already as --jq output.
case "$*" in
  *matching-refs/tags/v*)
    printf '%s\t%s\t%s\n' \
      v0.10.0 commit aaa \
      v0.11.0 commit bbb \
      v0.11.0-pr.5.1.1 commit ccc \
      v0.12.0-rc.1 commit ccc \
      v0.12.0 tag t0 ;;
  *git/tags/t0*) echo ddd ;;
  *) exit 1 ;;
esac
EOF
chmod +x "$stub/gh"

on() { PATH="$stub:$PATH" "$scripts/version-tags-on.sh" voiceflow/cli "$1"; }

expect "API: a stable tag" v0.11.0 on bbb
expect "API: -rc. counts, -pr. doesn't" v0.12.0-rc.1 on ccc
expect "API: an annotated tag is peeled" v0.12.0 on ddd
expect "API: an untagged commit" "" on eee

failing_gh=$scratch/failing
mkdir -p "$failing_gh"
printf '#!/bin/sh\nexit 1\n' > "$failing_gh/gh"
chmod +x "$failing_gh/gh"
if PATH="$failing_gh:$PATH" "$scripts/version-tags-on.sh" voiceflow/cli aaa >/dev/null 2>&1; then
  echo "FAIL API: a failed call must fail, not read as untagged"
  failures=$((failures + 1))
else
  echo "ok   API: a failed call fails"
fi

[ "$failures" -eq 0 ] || { echo "$failures failed"; exit 1; }
