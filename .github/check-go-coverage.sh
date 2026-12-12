#!/usr/bin/env bash
# Run in the measured module. Test-only emulator packages produce a header
# with no statements. Any non-test sources must be built and measured.
set -euo pipefail
export LC_ALL=C
sources=$(git ls-files -- '*.go' ':!*_test.go')
go list -tags "$2" -f '{{range .GoFiles}}{{$.Dir}}/{{.}}{{"\n"}}{{end}}{{range .CgoFiles}}{{$.Dir}}/{{.}}{{"\n"}}{{end}}' ./... |
  sed -e '/^$/d' -e "s|^$(pwd)/||" | sort > "$RUNNER_TEMP/covered-sources"
printf '%s\n' "$sources" | sed '/^$/d' | sort | diff -u - "$RUNNER_TEMP/covered-sources"

# Keep the columns: a missed branch fails even on an otherwise covered line.
awk -v require_code="$(test -s "$RUNNER_TEMP/covered-sources" && echo 1 || echo 0)" '
  NR == 1 { if ($0 !~ /^mode: (atomic|count|set)$/) bad=1; next }
  NF != 3 || $1 !~ /[.]go:[1-9][0-9]*[.][1-9][0-9]*,[1-9][0-9]*[.][1-9][0-9]*$/ || $2 !~ /^[0-9]+$/ || $3 !~ /^[0-9]+$/ {
    print "Invalid Go coverage record:", $0; bad=1; next
  }
  { statements+=$2 }
  $2 > 0 && $3 == 0 { print "Uncovered Go source range:", $1; bad=1 }
  END {
    if (!NR || (require_code && !statements)) { print "Missing Go coverage"; exit 1 }
    if (bad) { print "Expected a valid profile with zero uncovered Go lines"; exit 1 }
    print statements+0, "statements, zero uncovered Go lines"
  }
' "$1"
