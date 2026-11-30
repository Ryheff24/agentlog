#!/bin/sh
# Statement coverage per package, counted across the whole test suite: a
# package's code run by another package's tests counts as covered.
#
#   scripts/coverage.sh           print coverage
#   scripts/coverage.sh --update  record it as the baseline in coverage.txt
#   scripts/coverage.sh --check   fail if the total or any package fell below
#                                 the baseline
#
# The baseline only moves up by hand, with --update, after the new numbers
# have been looked at.
#
# The numbers are the same on every machine. The suite runs with -short, which
# leaves out the tests that read this machine's own logs, and with each
# harness pointed at an empty home, so nothing a test reads depends on what
# the person running it has been doing. Those tests still run in a plain
# `go test ./...`, which is where a harness's new record shape shows up.
set -eu
cd "$(dirname "$0")/.."
work=$(mktemp -d "${TMPDIR:-/tmp}/agentlog-cover.XXXXXX")
trap 'rm -rf "$work"' EXIT
profile="$work/profile" log="$work/test.log"
# Nothing here needs the version control stamp, and computing it writes to
# the module cache, which a sandboxed agent can't.
export GOFLAGS="${GOFLAGS:+$GOFLAGS }-buildvcs=false"
export CLAUDE_CONFIG_DIR="$work/claude" CODEX_HOME="$work/codex" COPILOT_HOME="$work/copilot"
# Only packages with tests are run; the rest are still measured through
# -coverpkg. (Running a package without tests under -coverpkg needs the
# covdata tool, which some Go installs leave out.)
tested=$(go list -f '{{if or .TestGoFiles .XTestGoFiles}}{{.ImportPath}}{{end}}' ./...)
# shellcheck disable=SC2086
if ! go test -short -count=1 -coverpkg=./... -coverprofile="$profile" $tested >"$log" 2>&1; then
	# A failing test leaves no table worth comparing. Say which, briefly; the
	# test's own run shows the rest.
	echo "coverage not measured: tests failed" >&2
	grep -E '^(--- FAIL|FAIL|panic:)|^[^[:space:]]+\.go:[0-9]+:[0-9]+: |^[[:space:]]+[^[:space:]]+_test\.go:[0-9]+:' "$log" | head -n 40 >&2 || tail -n 20 "$log" >&2
	exit 1
fi

# A block is covered if any test binary ran it.
table=$(awk -F'[: ]' 'NR > 1 {
	key = $1 ":" $2
	stmts[key] = $3
	if ($4 > 0) hit[key] = 1
	pkg = $1; sub(/\/[^\/]*$/, "", pkg); sub(/^github.com\/Ryheff24\/agentlog\//, "", pkg)
	owner[key] = pkg
}
END {
	for (k in stmts) {
		p = owner[k]; total[p] += stmts[k]; all += stmts[k]
		if (k in hit) { covered[p] += stmts[k]; allc += stmts[k] }
	}
	for (p in total) printf "%-22s %5.1f%%  %5d statements\n", p, 100 * covered[p] / total[p], total[p]
	printf "%-22s %5.1f%%  %5d statements\n", "TOTAL", 100 * allc / all, all
}' "$profile" | sort)

case "${1:-}" in
--update)
	printf '%s\n' "$table" > coverage.txt
	printf '%s\n' "$table"
	;;
--check)
	printf '%s\n' "$table" | awk 'NR == FNR { base[$1] = $2 + 0; next }
	($1 in base) && $2 + 0 < base[$1] - 0.05 {
		printf "coverage fell: %s %s, baseline %.1f%%\n", $1, $2, base[$1]; bad = 1
	}
	END { exit bad }' coverage.txt -
	;;
*)
	printf '%s\n' "$table"
	;;
esac
