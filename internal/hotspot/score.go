// Package hotspot combines git churn and code complexity into ranked hotspot scores.
// It implements the Tornhill "complexity × churn" methodology with recency-weighted churn.
package hotspot

import (
	"math"
	"sort"
	"strings"
	"time"

	"github.com/larsartmann/go-hotspot/internal/complexity"
	"github.com/larsartmann/go-hotspot/internal/git"
)

// ComplexityMetric selects which complexity measure to use for hotspot scoring.
type ComplexityMetric int

const (
	// MetricCyclomatic uses McCabe cyclomatic complexity (Go: true go/ast, other: estimated).
	MetricCyclomatic ComplexityMetric = iota
	// MetricIndentation uses indentation-based complexity (CodeScene-style, language-neutral).
	MetricIndentation
	// MetricSLOC uses source lines of code.
	MetricSLOC
)

// ChurnMetric selects which churn measure to use for hotspot scoring.
type ChurnMetric int

const (
	// ChurnWeighted uses recency-decayed churn (the default differentiator).
	ChurnWeighted ChurnMetric = iota
	// ChurnCommits uses raw commit count.
	ChurnCommits
	// ChurnLines uses raw lines added + deleted.
	ChurnLines
)

// ScoreOptions controls how hotspot scores are computed.
type ScoreOptions struct {
	Complexity ComplexityMetric
	Churn      ChurnMetric
}

// Result is the merged view of churn + complexity + hotspot score for one file.
type Result struct {
	Path        string
	Commits     int
	Added       int
	Deleted     int
	Churn       int
	Weighted    float64
	Authors     int
	AuthorNames []string
	Language    string
	SLOC        int
	Indentation int
	Cyclomatic  int
	Hotspot     float64 // in [0,1]: complexity share × churn share, each relative to the max
	FirstTouch  time.Time
	LastTouch   time.Time
}

// AgeDays returns the number of days since the file was last touched.
// Returns math.MaxInt32 when LastTouch is zero (unknown age), NOT 0, so that
// files with no git history are not mistaken for freshly-changed code.
func (r Result) AgeDays(now time.Time) int {
	if r.LastTouch.IsZero() {
		return math.MaxInt32
	}

	return int(now.Sub(r.LastTouch).Hours() / 24)
}

// SortOrder selects how results are ranked.
type SortOrder int

const (
	// SortHotspot ranks by descending hotspot score (most complex + churned first).
	SortHotspot SortOrder = iota
	// SortStable ranks by ascending hotspot score (least churned, most stable first).
	SortStable
	// SortChurn ranks by descending raw churn (most lines changed first).
	SortChurn
	// SortCommits ranks by descending commit count.
	SortCommits
	// SortComplexity ranks by descending cyclomatic complexity.
	SortComplexity
	// SortAge ranks by descending age (oldest untouched code first).
	SortAge
)

// ParseSortOrder maps a flag string to a SortOrder.
func ParseSortOrder(s string) SortOrder {
	switch strings.ToLower(s) {
	case "stable":
		return SortStable
	case "churn":
		return SortChurn
	case "commits", "commit":
		return SortCommits
	case "complexity", "cyc", "cyclomatic":
		return SortComplexity
	case "age", "stale", "old":
		return SortAge
	default:
		return SortHotspot
	}
}

// Sort reorders results by the given sort order. The now parameter is used for
// age-based sorting.
func Sort(results []Result, order SortOrder, now time.Time) {
	sort.Slice(results, func(i, j int) bool {
		if less, tie := lessByOrder(results[i], results[j], order); !tie {
			return less
		}

		return results[i].Path < results[j].Path
	})
}

// lessByOrder reports whether a sorts before b under the given order. The
// second return value is true when the primary keys tie; callers then break
// ties on path. A false tie with false less means b sorts first outright —
// the SortAge zero-time cases deliberately skip the path tie-break, exactly
// as before this extraction.
func lessByOrder(a, b Result, order SortOrder) (bool, bool) {
	switch order {
	case SortStable:
		// Ascending hotspot: stable files first.
		if a.Hotspot != b.Hotspot {
			return a.Hotspot < b.Hotspot, false
		}
	case SortChurn:
		if a.Churn != b.Churn {
			return a.Churn > b.Churn, false
		}
	case SortCommits:
		if a.Commits != b.Commits {
			return a.Commits > b.Commits, false
		}
	case SortComplexity:
		if a.Cyclomatic != b.Cyclomatic {
			return a.Cyclomatic > b.Cyclomatic, false
		}
	case SortAge:
		// Older LastTouch = more stale. Zero-time sorts last (unknown age).
		if a.LastTouch.IsZero() && !b.LastTouch.IsZero() {
			return false, false
		}

		if !a.LastTouch.IsZero() && b.LastTouch.IsZero() {
			return true, false
		}

		if !a.LastTouch.Equal(b.LastTouch) {
			return a.LastTouch.Before(b.LastTouch), false // earlier = older = first
		}
	default: // SortHotspot
		if a.Hotspot != b.Hotspot {
			return a.Hotspot > b.Hotspot, false
		}
	}

	return false, true
}

// Score combines git history and complexity analysis into ranked hotspot results.
// Both dimensions are normalized by their maximum across the analyzed files
// that have both complexity and churn, so the top of each dimension is 1.0 and
// a file's hotspot is its share of both.
// The scale does not shrink when more files are analyzed, which keeps absolute
// thresholds (--fail-above, --fail-risk) meaningful across project sizes.
// Recency is applied once, by the churn metric (--recency half-life).
func Score(
	history *git.History,
	complexities map[string]complexity.FileComplexity,
	opts ScoreOptions,
) []Result {
	results := make([]Result, 0, len(history.Files))

	var maxComplexity, maxChurn float64

	for path, fc := range history.Files {
		cx := complexities[path]
		r := Result{
			Path:        path,
			Commits:     fc.Commits,
			Added:       fc.Added,
			Deleted:     fc.Deleted,
			Churn:       fc.Churn(),
			Weighted:    fc.Weighted,
			Authors:     fc.AuthorCount(),
			AuthorNames: sortedAuthors(fc.Authors),
			Language:    cx.Language,
			SLOC:        cx.SLOC,
			Indentation: cx.Indentation,
			Cyclomatic:  cx.Cyclomatic,
			FirstTouch:  fc.FirstTouch,
			LastTouch:   fc.LastTouch,
		}
		results = append(results, r)

		// Only files with both complexity and churn can set the scale: a
		// branch-free bundle or a pure rename (zero churn) must not squash
		// every other score.
		if complexityValue(r, opts.Complexity) > 0 && churnValue(r, opts.Churn) > 0 {
			maxComplexity = max(maxComplexity, complexityValue(r, opts.Complexity))
			maxChurn = max(maxChurn, churnValue(r, opts.Churn))
		}
	}

	for i := range results {
		cx := complexityValue(results[i], opts.Complexity)
		ch := churnValue(results[i], opts.Churn)
		results[i].Hotspot = normalizedProduct(cx, maxComplexity, ch, maxChurn)
	}

	return results
}

// sortedAuthors converts an author set to a lexicographically sorted slice.
func sortedAuthors(authors map[string]struct{}) []string {
	names := make([]string, 0, len(authors))
	for name := range authors {
		names = append(names, name)
	}

	sort.Strings(names)

	return names
}

// complexityValue extracts the selected complexity metric from a result.
func complexityValue(r Result, m ComplexityMetric) float64 {
	switch m {
	case MetricIndentation:
		return float64(r.Indentation)
	case MetricSLOC:
		return float64(r.SLOC)
	default:
		return float64(r.Cyclomatic)
	}
}

// churnValue extracts the selected churn metric from a result.
func churnValue(r Result, m ChurnMetric) float64 {
	switch m {
	case ChurnCommits:
		return float64(r.Commits)
	case ChurnLines:
		return float64(r.Churn)
	default:
		return r.Weighted
	}
}

// normalizedProduct computes (cx / maxCx) × (ch / maxCh), both shares in [0,1].
// If either maximum is zero, returns 0 to avoid division by zero.
func normalizedProduct(cx, maxCx, ch, maxCh float64) float64 {
	if maxCx <= 0 || maxCh <= 0 {
		return 0
	}

	return (cx / maxCx) * (ch / maxCh)
}

// TopN returns the first n results, or all if n <= 0.
func TopN(results []Result, n int) []Result {
	if n <= 0 || n >= len(results) {
		return results
	}

	return results[:n]
}

// RiskBand classifies a hotspot score relative to the highest score in the
// result set: critical at 66% of the max or above, high at 33%, medium at 10%.
func RiskBand(score, maxScore float64) string {
	if maxScore <= 0 {
		return "unknown"
	}

	pct := score / maxScore

	switch {
	case pct >= 0.66:
		return "critical"
	case pct >= 0.33:
		return "high"
	case pct >= 0.10:
		return "medium"
	default:
		return "low"
	}
}

// MaxHotspot returns the highest hotspot score in the results, for risk banding.
func MaxHotspot(results []Result) float64 {
	if len(results) == 0 {
		return 0
	}

	highest := math.Inf(-1)
	for _, r := range results {
		if r.Hotspot > highest {
			highest = r.Hotspot
		}
	}

	if highest < 0 {
		return 0
	}

	return highest
}

// MaxFunctionHotspot returns the highest function hotspot score in the slice,
// for relative score display. Returns 0 for an empty slice.
func MaxFunctionHotspot(funcs []FunctionResult) float64 {
	var highest float64
	for _, fn := range funcs {
		if fn.Hotspot > highest {
			highest = fn.Hotspot
		}
	}

	return highest
}

// FunctionResult is a function-level hotspot ranking entry. The hotspot
// score is approximated by distributing the file's score proportionally
// to each function's cyclomatic complexity share.
type FunctionResult struct {
	File       string
	Function   string
	Cyclomatic int
	LineCount  int
	StartLine  int
	Hotspot    float64
}

// RankFunctions returns functions ranked by approximate hotspot score. Each
// function receives the file's hotspot in proportion to its decision points
// (cyclomatic complexity minus the base path), so a file's functions always
// split its score exactly; files without any decision point split it equally.
// Only Go files with function-level data are included. Returns at most topN
// results (0 = all).
func RankFunctions(
	results []Result,
	complexities map[string]complexity.FileComplexity,
	topN int,
) []FunctionResult {
	var funcs []FunctionResult

	for _, result := range results {
		fc, ok := complexities[result.Path]
		if !ok || fc.Cyclomatic == 0 || len(fc.Functions) == 0 {
			continue
		}

		var decisionPoints int

		for _, fn := range fc.Functions {
			decisionPoints += max(fn.Cyclomatic-1, 0)
		}

		if decisionPoints == 0 {
			decisionPoints = len(fc.Functions)
		}

		for _, fn := range fc.Functions {
			share := float64(max(fn.Cyclomatic-1, 0))
			if fc.Cyclomatic == 1 {
				share = 1
			}

			funcs = append(funcs, FunctionResult{
				File:       result.Path,
				Function:   fn.Name,
				Cyclomatic: fn.Cyclomatic,
				LineCount:  fn.LineCount,
				StartLine:  fn.StartLine,
				Hotspot:    result.Hotspot * share / float64(decisionPoints),
			})
		}
	}

	sort.Slice(funcs, func(i, j int) bool {
		return funcs[i].Hotspot > funcs[j].Hotspot
	})

	if topN > 0 && topN < len(funcs) {
		funcs = funcs[:topN]
	}

	return funcs
}
