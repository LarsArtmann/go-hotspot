#!/usr/bin/env bash
# Summarize a fleet measurement TSV produced by scripts/measure-fleet.sh.
# Usage: scripts/summarize-fleet.sh <after.tsv>
set -euo pipefail

file="${1:?usage: summarize-fleet.sh <after.tsv>}"

# shellcheck disable=SC2016
awk -F'\t' 'NR>1 && $2>=20 {print $3}' "$file" | sort -n | awk '
{a[NR]=$1}
END {
  print "repos with >=20 files: n=" NR
  print "  max-score min=" a[1], "p10=" a[int(NR*.1)], "p25=" a[int(NR*.25)], "median=" a[int(NR*.5)], "p75=" a[int(NR*.75)], "max=" a[NR]
}'
# shellcheck disable=SC2016
awk -F'\t' 'NR>1 && $2>=20 {c+=$4; h+=$5; m+=$6; l+=$7} END {print "  files crit=" c, "high=" h, "med=" m, "low=" l}' "$file"
# shellcheck disable=SC2016
awk -F'\t' 'NR>1 && $2>=20 {v=$3; if (v>=0.66) rc++; else if (v>=0.33) rh++; else if (v>=0.10) rm++; else rl++}
END {print "  repos by max score: crit=" rc, "high=" rh, "med=" rm, "low=" rl}' "$file"
