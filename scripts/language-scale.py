#!/usr/bin/env python3
"""Per-language complexity scale of a go-hotspot binary across repositories.

Usage: scripts/language-scale.py <go-hotspot-binary> <repo> [<repo> ...]

Runs each repository with the --ext auto profile and prints, per language,
its share of SLOC and cyclomatic complexity and the complexity per 100 SLOC.
Use it to check that non-Go languages are scored on the same scale as Go.
"""

import collections
import csv
import subprocess
import sys


def main() -> int:
    if len(sys.argv) < 3:
        print(__doc__, file=sys.stderr)
        return 1
    binary, repos = sys.argv[1], sys.argv[2:]
    for repo in repos:
        run = subprocess.run(
            [
                binary,
                "--format",
                "csv",
                "--top",
                "0",
                "--since",
                "1 year",
                "--ext",
                "auto",
                "--no-header",
                ".",
            ],
            cwd=repo,
            capture_output=True,
            text=True,
            check=False,
        )
        rows = list(csv.DictReader(run.stdout.splitlines()))
        per_language = collections.defaultdict(lambda: [0, 0, 0])
        for row in rows:
            stats = per_language[row["language"]]
            stats[0] += 1
            stats[1] += int(row["sloc"])
            stats[2] += int(row["cyclomatic"])
        total_sloc = sum(s[1] for s in per_language.values())
        total_cyc = sum(s[2] for s in per_language.values())
        print(repo.rstrip("/").split("/")[-1])
        for lang, stats in sorted(per_language.items(), key=lambda item: -item[1][2])[
            :4
        ]:
            sloc_pct = 100 * stats[1] / max(total_sloc, 1)
            cyc_pct = 100 * stats[2] / max(total_cyc, 1)
            per_100 = 100 * stats[2] / max(stats[1], 1)
            print(
                f"  {lang:12} files={stats[0]:5} sloc%={sloc_pct:5.1f} cyc%={cyc_pct:5.1f} cyc/100sloc={per_100:5.1f}"
            )
        top = sorted(rows, key=lambda row: -float(row["hotspot"]))[:10]
        print(
            "  top10 langs:", dict(collections.Counter(row["language"] for row in top))
        )
    return 0


if __name__ == "__main__":
    sys.exit(main())
