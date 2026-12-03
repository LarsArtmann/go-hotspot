#!/usr/bin/env bash
# Measures the hotspot score scale of a go-hotspot binary across the fleet.
# Usage: scripts/measure-fleet.sh <binary> [repo-count] [repos-dir]
# Prints one TSV row per repository (overview's invocation, --ext auto):
# name, files, max score, critical, high, medium, low, top file language.
set -euo pipefail

binary="${1:?usage: measure-fleet.sh <binary> [repo-count] [repos-dir]}"
count="${2:-70}"
root="${3:-$HOME/projects}"

echo -e "repo\tfiles\tmax\tcrit\thigh\tmed\tlow\ttoplang"

find "$root" -maxdepth 2 -name .git -type d | sed 's#/\.git$##' | sort | head -n "$count" | while read -r repo; do
	csv=$(cd "$repo" && "$binary" --format csv --top 0 --since "1 year" --ext auto \
		--exclude-message '^chore: auto-commit|^Daemon: true' --no-coupling --no-insights \
		--no-header . 2>/dev/null) || continue
	echo "$csv" | awk -F, -v name="$(basename "$repo")" '
		NR == 1 { next }
		NR == 2 { top = $2 }
		{
			s = $(NF-1) + 0
			if (s > max) max = s
			r = $NF
			if (r == "critical") c++; else if (r == "high") h++; else if (r == "medium") m++; else l++
		}
		END { printf "%s\t%d\t%.3f\t%d\t%d\t%d\t%d\t%s\n", name, NR - 1, max, c, h, m, l, top }'
done
