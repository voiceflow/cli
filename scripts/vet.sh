#!/usr/bin/env bash
# go vet ./..., minus the one finding Speakeasy produces on purpose.
#
# Speakeasy generates each OpenAPI `const` property as an unexported struct
# field carrying both a json tag and a `const:"…"` tag. Its own JSON code reads
# those fields by reflection (internal/sdk/sdkinternal/utils/json.go), so the
# pattern is deliberate. go vet's structtag check reports every one of them:
#
#   struct field readOnly has json tag but is not exported
#
# The fields are regenerated several times a day, so they cannot be fixed in
# place, and vet has no inline ignore. Master's Vet step went red on
# 2026-10-06, when the API spec gained its first const properties, and has
# stayed red since.
#
# This script drops exactly that finding, and only on a line that has a const
# tag. Everything else vet reports still fails the run, including the same
# message for an ordinary unexported field, and so does vet failing to build.
#
# Usage: scripts/vet.sh [packages]   (default ./...)

set -uo pipefail

if [ "$#" -eq 0 ]; then
  set -- ./...
fi

output=$(go vet "$@" 2>&1)
status=$?
if [ "$status" -eq 0 ]; then
  exit 0
fi

finding='^(.+\.go):([0-9]+):[0-9]+: struct field [A-Za-z0-9_]+ has json tag but is not exported$'
ignored=0
kept=""
header=""

while IFS= read -r line; do
  case "$line" in
    "go: downloading "*)
      # go fetching a module, not a finding. CI starts with an empty module
      # cache, so vet's output there has these lines too, and they failed
      # every run with exit 1 while the same code passed with a warm cache.
      continue
      ;;
    "# "*)
      # A package header. Print it only if a finding under it is kept.
      header="$line"
      continue
      ;;
  esac
  if [[ "$line" =~ $finding ]] && sed -n "${BASH_REMATCH[2]}p" "${BASH_REMATCH[1]}" | grep -q 'const:"'; then
    ignored=$((ignored + 1))
    continue
  fi
  if [ -n "$header" ]; then
    kept+="$header"$'\n'
    header=""
  fi
  kept+="$line"$'\n'
done <<< "$output"

if [ -n "$kept" ]; then
  printf '%s' "$kept" >&2
  exit "$status"
fi

echo "go vet: passed, ignoring $ignored Speakeasy const field(s) (see scripts/vet.sh)"
