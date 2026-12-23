#!/usr/bin/env bash
# Runs the tests and prints a readable report: per-package test counts and timing,
# failures with their output, per-package coverage, total and the least covered functions.
# Needs jq. Usage: scripts/test.sh [go test flags], e.g. scripts/test.sh -race
set -uo pipefail

MIN=${COVER_MIN:-80}   # coverage % shown in green from here up
WORST=${COVER_WORST:-10}
PROFILE=coverage.out
MODULE=$(go list -m)
LOG=$(mktemp)
trap 'rm -f "$LOG"' EXIT

if [ -t 1 ]; then R=$'\e[31m' G=$'\e[32m' Y=$'\e[33m' B=$'\e[1m' D=$'\e[2m' N=$'\e[0m'; else R= G= Y= B= D= N=; fi
command -v jq >/dev/null || { echo "scripts/test.sh needs jq"; exit 2; }

# -coverpkg so packages tested from elsewhere (blocks, inlines, props) get real numbers
go test -json -coverpkg=./... -coverprofile="$PROFILE" "$@" ./... >"$LOG" 2>&1
rc=$?

# A build error is not JSON: show it as is.
if ! jq -e . "$LOG" >/dev/null 2>&1; then grep -v '^{' "$LOG"; fi

echo "${B}Tests${N}"
jq -rs --arg m "$MODULE/" '
  map(select(.Action == "pass" or .Action == "fail" or .Action == "skip"))
  | group_by(.Package)[]
  | { pkg: (.[0].Package | ltrimstr($m) | if . == $m[:-1] then "." else . end),
      pass: map(select(.Test and .Action == "pass")) | length,
      fail: map(select(.Test and .Action == "fail")) | length,
      skip: map(select(.Test and .Action == "skip")) | length,
      res:  (map(select(.Test == null)) | .[0] // {}) }
  | [.pkg, .pass, .fail, .skip, (.res.Action // "-"), ((.res.Elapsed // 0) | tostring)] | @tsv
' "$LOG" 2>/dev/null | sort | awk -F'\t' -v R="$R" -v G="$G" -v Y="$Y" -v D="$D" -v N="$N" '
  { tp += $2; tf += $3; ts += $4
    if ($5 == "fail") c = R "FAIL"; else if ($2 + $3 == 0) c = D "none"; else c = G "ok  "
    printf "  %s%s  %-22s %4d passed", c, N, $1, $2
    if ($3) printf "  %s%d failed%s", R, $3, N
    if ($4) printf "  %s%d skipped%s", Y, $4, N
    printf "  %s%ss%s\n", D, $6, N }
  END { printf "  %s%d passed%s", G, tp, N
        if (tf) printf ", %s%d failed%s", R, tf, N
        if (ts) printf ", %s%d skipped%s", Y, ts, N
        print "" }'

# Output of every failing test, top-level only (subtest output is included in its parent).
failed=$(jq -rs 'map(select(.Action == "fail" and .Test and (.Test | contains("/") | not))) | .[] | "\(.Package) \(.Test)"' "$LOG" 2>/dev/null)
if [ -n "$failed" ]; then
  echo; echo "${R}${B}Failures${N}"
  while read -r pkg test; do
    echo "${R}--- $test${N} ${D}($pkg)${N}"
    jq -rj --arg p "$pkg" --arg t "$test" \
      'select(.Action == "output" and .Package == $p and .Test and (.Test == $t or (.Test | startswith($t + "/")))) | .Output' "$LOG" |
      grep -vE '^\s*(=== (RUN|PAUSE|CONT|NAME)|--- PASS)'
  done <<<"$failed"
fi
# Package-level failures with no failing test (panic in init, TestMain, build error).
jq -rj 'select(.Action == "output" and .Test == null and (.Output | test("panic|FAIL|cannot|undefined"))) | .Output' "$LOG" 2>/dev/null |
  grep -vE '^(FAIL|ok)(\s|$)' | sed "s/^/  ${R}/;s/$/${N}/"

if [ -s "$PROFILE" ]; then
  echo; echo "${B}Coverage${N} ${D}(statements, all packages)${N}"
  # With -coverpkg every test binary writes every block: a block is covered if any binary hit it.
  awk -v m="$MODULE/" -v min="$MIN" -v R="$R" -v G="$G" -v Y="$Y" -v D="$D" -v N="$N" '
    NR > 1 { split($1, a, ":"); f = a[1]; sub(m, "", f); p = f; sub("/[^/]*$", "", p); if (p == f) p = "."
             stm[$1] = $2; pk[$1] = p; if ($3 > 0) hit[$1] = 1 }
    END {
      for (b in stm) { t[pk[b]] += stm[b]; T += stm[b]; if (b in hit) { c[pk[b]] += stm[b]; C += stm[b] } }
      for (p in t) printf "%s\t%d\t%d\n", p, c[p], t[p]
      printf "TOTAL\t%d\t%d\n", C, T
    }' "$PROFILE" | sort | awk -F'\t' -v min="$MIN" -v R="$R" -v G="$G" -v Y="$Y" -v B="$B" -v D="$D" -v N="$N" '
    function line(name, c, t,   pct, col, bar, i, w) {
      pct = t ? 100 * c / t : 0; col = pct >= min ? G : (pct >= min / 2 ? Y : R)
      w = int(pct / 5 + 0.5); bar = ""
      for (i = 0; i < 20; i++) bar = bar (i < w ? "█" : "░")
      printf "  %-22s %s%s %5.1f%%%s  %s%d/%d%s\n", name, col, bar, pct, N, D, c, t, N }
    $1 == "TOTAL" { tot = $0; next }
    { line($1, $2, $3) }
    END { split(tot, a, "\t"); line(B "total" N "         ", a[2], a[3]) }'

  echo; echo "${B}Least covered functions${N} ${D}(COVER_WORST=$WORST; full report: go tool cover -html=$PROFILE)${N}"
  go tool cover -func="$PROFILE" | grep -v "^total:" | sed "s|^$MODULE/||" | sort -k3 -n | head -n "$WORST" |
    awk -v R="$R" -v N="$N" '{ printf "  %s%7s%s  %-30s %s\n", R, $3, N, $2, $1 }'
fi

exit $rc
