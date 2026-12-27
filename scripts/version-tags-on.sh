#!/usr/bin/env bash
# Prints the version tags GitHub has on a commit right now, one per line, or
# nothing. .github/workflows/tag.yaml runs it just before it creates a tag,
# since creator-app's update_cli job can tag the same commit after tag.yaml's
# checkout fetched the tags. Needs gh, signed in or with GH_TOKEN.
#
#   scripts/version-tags-on.sh <owner/repo> <commit sha>
#
# Like next-tag.sh, a -pr. tag isn't a version: prerelease.yaml puts one on a
# PR's head. Annotated tags are peeled to the commit they point at.

set -euo pipefail

repo=$1
sha=$2

gh api --paginate "repos/${repo}/git/matching-refs/tags/v" \
  --jq '.[] | [(.ref | ltrimstr("refs/tags/")), .object.type, .object.sha] | @tsv' \
  | while IFS=$'\t' read -r tag type object; do
      case $tag in *-pr.*) continue ;; esac
      if [ "$type" = tag ]; then
        object=$(gh api "repos/${repo}/git/tags/${object}" --jq .object.sha)
      fi
      if [ "$object" = "$sha" ]; then
        echo "$tag"
      fi
    done
