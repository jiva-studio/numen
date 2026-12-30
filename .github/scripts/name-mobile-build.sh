#!/usr/bin/env bash
# Prints the code and the name of a build of a mobile app as outputs of a step. A store takes a code only once and only
# above the codes it holds; the code is the minutes since 2026, so the caller runs one build at a time.
#
# RUN           the number of the workflow run
# VERSION_NAME  the name to use in place of <year>.<month>.<RUN>
set -euo pipefail

started=1767225600 # 2026-01-01T00:00:00Z
echo "code=$(( ($(date -u +%s) - started) / 60 ))"
echo "name=${VERSION_NAME:-$(date -u +%Y.%-m).$RUN}"
