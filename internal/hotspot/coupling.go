package hotspot

import (
	"sort"

	"github.com/larsartmann/go-hotspot/internal/git"
)

// CouplingPair represents two files that tend to change together.
type CouplingPair struct {
	FileA         string
	FileB         string
	SharedCommits int     // commits where both files changed
	Degree        float64 // coupling percentage: shared commits / average revisions × 100
}

// CouplingOptions controls temporal coupling analysis thresholds.
type CouplingOptions struct {
	MinSharedCommits int     // minimum co-changes to report (code-maat --min-shared-revs, default 5)
	MinRevs          int     // minimum revisions of each file counted for coupling (code-maat --min-revs, default 5)
	MinDegree        float64 // minimum coupling degree to report (default 30%)
	MaxPairs         int     // maximum pairs to return (0 = all)
}

// DefaultCouplingOptions returns code-maat-compatible defaults.
func DefaultCouplingOptions() CouplingOptions {
	return CouplingOptions{
		MinSharedCommits: 5,
		MinRevs:          5,
		MinDegree:        30.0,
		MaxPairs:         0,
	}
}

// Coupling analyzes temporal coupling from git history.
// The degree formula follows code-maat:
//
//	degree = (sharedCommits / avg(revsA, revsB)) × 100
//
// where revs is each file's number of coupling-eligible revisions (commits
// below the mega-commit guard). A pair is reported when it has at least
// MinSharedCommits co-changes, each file has at least MinRevs revisions, and
// the degree reaches MinDegree.
func Coupling(history *git.History, opts CouplingOptions) []CouplingPair {
	var pairs []CouplingPair

	for pathA, fcA := range history.Files {
		for pathB, shared := range fcA.CommitsWith {
			if pathA >= pathB || shared < opts.MinSharedCommits {
				continue
			}

			fcB := history.Files[pathB]
			if fcB == nil {
				continue
			}

			revsA, revsB := float64(fcA.CouplingRevs), float64(fcB.CouplingRevs)
			if revsA <= 0 || revsB <= 0 || revsA < float64(opts.MinRevs) || revsB < float64(opts.MinRevs) {
				continue
			}

			degree := float64(shared) / ((revsA + revsB) / 2.0) * 100.0
			if degree < opts.MinDegree {
				continue
			}

			pairs = append(pairs, CouplingPair{
				FileA:         pathA,
				FileB:         pathB,
				SharedCommits: shared,
				Degree:        degree,
			})
		}
	}

	sort.Slice(pairs, func(i, j int) bool {
		if pairs[i].Degree != pairs[j].Degree {
			return pairs[i].Degree > pairs[j].Degree
		}

		if pairs[i].SharedCommits != pairs[j].SharedCommits {
			return pairs[i].SharedCommits > pairs[j].SharedCommits
		}

		if pairs[i].FileA != pairs[j].FileA {
			return pairs[i].FileA < pairs[j].FileA
		}

		return pairs[i].FileB < pairs[j].FileB
	})

	if opts.MaxPairs > 0 && len(pairs) > opts.MaxPairs {
		pairs = pairs[:opts.MaxPairs]
	}

	return pairs
}
