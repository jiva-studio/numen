#!/usr/bin/env bash
# Prints the id of the newest mutation.yml run on main that left the merged cache of a target, the
# artifact merged-cache-<target>, or nothing when no such artifact is kept.
#
#   find-mutation-cache.sh <target>
set -euo pipefail

target=$1
gh api "repos/$GITHUB_REPOSITORY/actions/artifacts?name=merged-cache-$target&per_page=100" -q '
  [.artifacts[] | select((.expired | not) and .workflow_run.head_branch == "main")]
  | sort_by(.created_at) | last | .workflow_run.id // empty'
