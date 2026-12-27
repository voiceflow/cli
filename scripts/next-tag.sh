#!/usr/bin/env bash
# Prints the tag the next release of a commit gets, or nothing when that
# commit is already released. .github/workflows/tag.yaml runs it on every push
# to master; run it locally the same way to see what a push would tag.
#
#   scripts/next-tag.sh [commit]   commit defaults to HEAD
#
# The next tag bumps the minor version of the latest stable tag: v0.369.0 is
# followed by v0.370.0. Every release so far is 0.x.0, whatever the commits
# in it were, and creator-app's update_cli job and prerelease.yaml bump the
# same way. Patch versions stay free for a hand-cut recovery release
# (npm/README.md, invariant 6).
#
# Prerelease tags (v0.255.0-pr.31.1.1, v0.256.0-rc.1) are never the base: a
# PR build or an rc must not move the next stable version.
#
# Prints nothing when the commit already has a v* tag, or when the latest
# stable tag is on the commit's descendant, so a late run for an older push
# can't tag behind a newer release. A -pr. tag doesn't count: prerelease.yaml
# tags a PR's head, which is also the master commit when a PR is merged by
# fast-forward. An -rc. tag does, as someone cut it by hand. It needs the tags
# fetched.

set -euo pipefail

commit=$(git rev-parse --verify "${1:-HEAD}^{commit}")

existing=$(git tag --list 'v*' --points-at "$commit" | grep -v -- '-pr\.' || true)
if [ -n "$existing" ]; then
  echo "${commit:0:7} is already tagged: $(echo "$existing" | tr '\n' ' ')" >&2
  exit 0
fi

latest=$(git tag --list 'v*' --sort=-v:refname \
  | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' \
  | head -n1 || true)

if [ -n "$latest" ] && git merge-base --is-ancestor "$commit" "$latest"; then
  echo "${commit:0:7} is already released in $latest" >&2
  exit 0
fi

IFS=. read -r major minor _patch <<< "${latest:-v0.0.0}"
major=${major#v}
echo "v${major}.$((minor + 1)).0"
