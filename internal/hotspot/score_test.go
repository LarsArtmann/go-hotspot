package hotspot

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/larsartmann/go-hotspot/internal/complexity"
	"github.com/larsartmann/go-hotspot/internal/git"
)

func makeHistory(files map[string]*git.FileChurn) *git.History {
	return &git.History{Files: files}
}

func TestScoreBasicRanking(t *testing.T) {
	now := time.Date(2026, 8, 10, 0, 0, 0, 0, time.UTC)
	history := makeHistory(map[string]*git.FileChurn{
		"big.go": {
			Path:     "big.go",
			Commits:  10,
			Added:    100,
			Deleted:  50,
			Weighted: 150,
			Authors:  map[string]struct{}{"A": {}},
		},
		"small.go": {
			Path:     "small.go",
			Commits:  2,
			Added:    10,
			Deleted:  5,
			Weighted: 15,
			Authors:  map[string]struct{}{"B": {}},
		},
	})
	cx := map[string]complexity.FileComplexity{
		"big.go":   {Path: "big.go", Cyclomatic: 20, SLOC: 200, Indentation: 100},
		"small.go": {Path: "small.go", Cyclomatic: 2, SLOC: 20, Indentation: 10},
	}

	results := Score(history, cx, ScoreOptions{Complexity: MetricCyclomatic, Churn: ChurnWeighted})
	Sort(results, SortHotspot, now)

	if len(results) != 2 {
		t.Fatalf("got %d results, want 2", len(results))
	}

	if results[0].Path != "big.go" {
		t.Errorf("top result = %s, want big.go", results[0].Path)
	}
	// big.go should have a much higher hotspot than small.go
	if results[0].Hotspot <= results[1].Hotspot {
		t.Errorf("big.go hotspot (%.4f) should exceed small.go (%.4f)", results[0].Hotspot, results[1].Hotspot)
	}
}

func TestScoreNormalization(t *testing.T) {
	// Two files: one has all the complexity, other has all the churn.
	history := makeHistory(map[string]*git.FileChurn{
		"complex.go": {
			Path:     "complex.go",
			Commits:  1,
			Added:    1,
			Deleted:  0,
			Weighted: 1,
			Authors:  map[string]struct{}{},
		},
		"churny.go": {
			Path:     "churny.go",
			Commits:  100,
			Added:    1000,
			Deleted:  500,
			Weighted: 1500,
			Authors:  map[string]struct{}{},
		},
	})
	cx := map[string]complexity.FileComplexity{
		"complex.go": {Path: "complex.go", Cyclomatic: 100, SLOC: 1000},
		"churny.go":  {Path: "churny.go", Cyclomatic: 1, SLOC: 10},
	}

	results := Score(history, cx, ScoreOptions{Complexity: MetricCyclomatic, Churn: ChurnWeighted})

	// Both hotspot scores should be between 0 and 1 (product of two normalized fractions).
	for _, r := range results {
		if r.Hotspot < 0 || r.Hotspot > 1 {
			t.Errorf("%s hotspot = %.4f, should be in [0,1]", r.Path, r.Hotspot)
		}
	}
}

func TestScoreChurnMetricChoice(t *testing.T) {
	history := makeHistory(map[string]*git.FileChurn{
		"a.go": {Path: "a.go", Commits: 50, Added: 10, Deleted: 5, Weighted: 3, Authors: map[string]struct{}{}},
		"b.go": {Path: "b.go", Commits: 1, Added: 1000, Deleted: 500, Weighted: 1500, Authors: map[string]struct{}{}},
	})
	cx := map[string]complexity.FileComplexity{
		"a.go": {Path: "a.go", Cyclomatic: 10, SLOC: 100},
		"b.go": {Path: "b.go", Cyclomatic: 10, SLOC: 100},
	}

	now := time.Date(2026, 8, 10, 0, 0, 0, 0, time.UTC)

	// With commit-count churn: a.go (50 commits) should rank higher.
	byCommits := Score(history, cx, ScoreOptions{Complexity: MetricCyclomatic, Churn: ChurnCommits})
	Sort(byCommits, SortHotspot, now)

	if byCommits[0].Path != "a.go" {
		t.Errorf("by commits, top = %s, want a.go", byCommits[0].Path)
	}

	// With weighted churn: b.go (1500 weighted) should rank higher.
	byWeighted := Score(history, cx, ScoreOptions{Complexity: MetricCyclomatic, Churn: ChurnWeighted})
	Sort(byWeighted, SortHotspot, now)

	if byWeighted[0].Path != "b.go" {
		t.Errorf("by weighted, top = %s, want b.go", byWeighted[0].Path)
	}
}

func TestScoreEmptyHistory(t *testing.T) {
	history := makeHistory(map[string]*git.FileChurn{})

	results := Score(history, nil, ScoreOptions{})
	if len(results) != 0 {
		t.Errorf("empty history should yield 0 results, got %d", len(results))
	}
}

func TestRiskBand(t *testing.T) {
	maxScore := 0.5

	cases := map[float64]string{
		0.50:  "critical",
		0.20:  "high",
		0.075: "medium",
		0.01:  "low",
		0.00:  "low",
	}

	for score, want := range cases {
		if got := RiskBand(score, maxScore); got != want {
			t.Errorf("RiskBand(%.2f, %.2f) = %q, want %q", score, maxScore, got, want)
		}
	}

	if got := RiskBand(0.5, 0); got != "unknown" {
		t.Errorf("RiskBand with zero max = %q, want unknown", got)
	}
}

func TestScoreMaxNormalized(t *testing.T) {
	// The file that tops both dimensions scores 1.0, and adding files that
	// are not new maxima leaves every other score untouched.
	history := makeHistory(map[string]*git.FileChurn{
		"top.go":  {Path: "top.go", Commits: 10, Added: 100, Deleted: 50, Weighted: 150},
		"half.go": {Path: "half.go", Commits: 5, Added: 10, Deleted: 5, Weighted: 75},
		"tiny.go": {Path: "tiny.go", Commits: 1, Added: 1, Deleted: 0, Weighted: 15},
	})
	cx := map[string]complexity.FileComplexity{
		"top.go":  {Cyclomatic: 20},
		"half.go": {Cyclomatic: 10},
		"tiny.go": {Cyclomatic: 5},
	}

	results := Score(history, cx, ScoreOptions{})

	want := map[string]float64{"top.go": 1, "half.go": 0.25, "tiny.go": 0.025}

	for _, r := range results {
		if diff := r.Hotspot - want[r.Path]; diff > 1e-9 || diff < -1e-9 {
			t.Errorf("%s hotspot = %.6f, want %.6f", r.Path, r.Hotspot, want[r.Path])
		}
	}

	for i := range 50 {
		history.Files[fmt.Sprintf("filler%d.go", i)] = &git.FileChurn{Path: "filler", Commits: 1, Weighted: 1}
	}

	for _, r := range Score(history, cx, ScoreOptions{}) {
		if _, known := want[r.Path]; known {
			if diff := r.Hotspot - want[r.Path]; diff > 1e-9 || diff < -1e-9 {
				t.Errorf("after adding files %s hotspot = %.6f, want %.6f", r.Path, r.Hotspot, want[r.Path])
			}
		}
	}
}

func TestScoreZeroChurnFileDoesNotSetScale(t *testing.T) {
	// A pure rename leaves churn 0; however complex, it must not define the
	// complexity maximum and squash every real hotspot.
	history := makeHistory(map[string]*git.FileChurn{
		"bundle.js": {Path: "bundle.js", Commits: 1, Weighted: 0},
		"hot.go":    {Path: "hot.go", Commits: 10, Weighted: 100},
		"warm.go":   {Path: "warm.go", Commits: 5, Weighted: 50},
	})
	cx := map[string]complexity.FileComplexity{
		"bundle.js": {Cyclomatic: 20000},
		"hot.go":    {Cyclomatic: 20},
		"warm.go":   {Cyclomatic: 10},
	}

	results := Score(history, cx, ScoreOptions{})

	want := map[string]float64{"bundle.js": 0, "hot.go": 1, "warm.go": 0.25}

	for _, r := range results {
		if diff := r.Hotspot - want[r.Path]; diff > 1e-9 || diff < -1e-9 {
			t.Errorf("%s hotspot = %.6f, want %.6f", r.Path, r.Hotspot, want[r.Path])
		}
	}
}

func TestScoreRankingMatchesSumNormalization(t *testing.T) {
	// Max-normalization is a positive constant times sum-normalization, so
	// the order must not change relative to the previous formula.
	history := makeHistory(map[string]*git.FileChurn{
		"big.go":   {Path: "big.go", Commits: 10, Weighted: 150},
		"small.go": {Path: "small.go", Commits: 2, Weighted: 15},
	})
	cx := map[string]complexity.FileComplexity{
		"big.go":   {Cyclomatic: 20},
		"small.go": {Cyclomatic: 2},
	}

	results := Score(history, cx, ScoreOptions{})
	Sort(results, SortHotspot, time.Now())

	if results[0].Path != "big.go" || results[0].Hotspot != 1 {
		t.Errorf("top = %s %.4f, want big.go 1.0", results[0].Path, results[0].Hotspot)
	}

	if diff := results[1].Hotspot - 0.01; diff > 1e-9 || diff < -1e-9 {
		t.Errorf("small.go hotspot = %.6f, want 0.01", results[1].Hotspot)
	}
}

func TestCouplingPerfectDegree(t *testing.T) {
	// Two files that ALWAYS change together.
	history := makeHistory(map[string]*git.FileChurn{
		"a.go": {Path: "a.go", Commits: 10, CouplingRevs: 10, CommitsWith: map[string]int{"b.go": 10}},
		"b.go": {Path: "b.go", Commits: 10, CouplingRevs: 10, CommitsWith: map[string]int{"a.go": 10}},
	})

	pairs := Coupling(history, CouplingOptions{MinSharedCommits: 5, MinDegree: 0})
	if len(pairs) != 1 {
		t.Fatalf("got %d pairs, want 1", len(pairs))
	}

	p := pairs[0]
	if p.SharedCommits != 10 {
		t.Errorf("shared = %d, want 10", p.SharedCommits)
	}
	// degree = 10 / avg(10, 10) * 100 = 100%
	if p.Degree != 100 {
		t.Errorf("degree = %.1f, want 100", p.Degree)
	}
}

func TestCouplingPartialDegree(t *testing.T) {
	// A has 4 revisions, B has 2, they share 2: the true mean is 3, so
	// degree = 2/3 × 100 ≈ 66.7% (code-maat does not round the mean).
	history := makeHistory(map[string]*git.FileChurn{
		"a.go": {Path: "a.go", Commits: 4, CouplingRevs: 4, CommitsWith: map[string]int{"b.go": 2}},
		"b.go": {Path: "b.go", Commits: 2, CouplingRevs: 2, CommitsWith: map[string]int{"a.go": 2}},
	})

	pairs := Coupling(history, CouplingOptions{MinSharedCommits: 1, MinDegree: 0})
	if len(pairs) != 1 {
		t.Fatalf("got %d pairs, want 1", len(pairs))
	}

	if diff := pairs[0].Degree - 200.0/3.0; diff > 1e-9 || diff < -1e-9 {
		t.Errorf("degree = %.4f, want 66.6667", pairs[0].Degree)
	}
}

func TestCouplingOddMeanNotRoundedDown(t *testing.T) {
	// Revisions 3 and 4 share 3: code-maat gives 3/3.5 = 85.7%; rounding the
	// mean up to 4 would give 75% and could drop the pair at a 80% cutoff.
	history := makeHistory(map[string]*git.FileChurn{
		"a.go": {Path: "a.go", Commits: 3, CouplingRevs: 3, CommitsWith: map[string]int{"b.go": 3}},
		"b.go": {Path: "b.go", Commits: 4, CouplingRevs: 4, CommitsWith: map[string]int{"a.go": 3}},
	})

	pairs := Coupling(history, CouplingOptions{MinSharedCommits: 3, MinDegree: 80})
	if len(pairs) != 1 {
		t.Fatalf("got %d pairs, want 1", len(pairs))
	}

	if diff := pairs[0].Degree - 600.0/7.0; diff > 1e-9 || diff < -1e-9 {
		t.Errorf("degree = %.4f, want 85.7143", pairs[0].Degree)
	}
}

func TestCouplingMinRevsIsSeparateFromMinShared(t *testing.T) {
	history := makeHistory(map[string]*git.FileChurn{
		"a.go": {Path: "a.go", Commits: 6, CouplingRevs: 4, CommitsWith: map[string]int{"b.go": 2}},
		"b.go": {Path: "b.go", Commits: 6, CouplingRevs: 4, CommitsWith: map[string]int{"a.go": 2}},
	})

	// Four revisions and 2 shared pass MinSharedCommits=2 but not MinRevs=5.
	if pairs := Coupling(history, CouplingOptions{MinSharedCommits: 2, MinRevs: 5, MinDegree: 0}); len(pairs) != 0 {
		t.Errorf("got %d pairs, want 0 with MinRevs=5 and 2 shared revisions", len(pairs))
	}

	if pairs := Coupling(history, CouplingOptions{MinSharedCommits: 2, MinRevs: 4, MinDegree: 0}); len(pairs) != 1 {
		t.Errorf("got %d pairs, want 1 with MinRevs=4", len(pairs))
	}
}

func TestCouplingMinRevsAppliesToPairAverage(t *testing.T) {
	// code-maat gates on the pair's average revisions: (2 + 10) / 2 = 6
	// passes MinRevs=5 even though a.go alone has only two revisions.
	history := makeHistory(map[string]*git.FileChurn{
		"a.go": {Path: "a.go", Commits: 6, CouplingRevs: 2, CommitsWith: map[string]int{"b.go": 2}},
		"b.go": {Path: "b.go", Commits: 6, CouplingRevs: 10, CommitsWith: map[string]int{"a.go": 2}},
	})

	pairs := Coupling(history, CouplingOptions{MinSharedCommits: 2, MinRevs: 5, MinDegree: 0})
	if len(pairs) != 1 || math.Abs(pairs[0].Degree-100.0/3.0) > 1e-9 {
		t.Fatalf("got %+v, want one pair at degree %.3f", pairs, 100.0/3.0)
	}

	if pairs := Coupling(history, CouplingOptions{MinSharedCommits: 2, MinRevs: 7, MinDegree: 0}); len(pairs) != 0 {
		t.Errorf("got %d pairs, want 0 with MinRevs=7 above the average of 6", len(pairs))
	}
}

func TestCouplingUsesCouplingEligibleRevisions(t *testing.T) {
	// a.go has 10 commits but only 4 were small enough to count for coupling.
	history := makeHistory(map[string]*git.FileChurn{
		"a.go": {Path: "a.go", Commits: 10, CouplingRevs: 4, CommitsWith: map[string]int{"b.go": 4}},
		"b.go": {Path: "b.go", Commits: 4, CouplingRevs: 4, CommitsWith: map[string]int{"a.go": 4}},
	})

	pairs := Coupling(history, CouplingOptions{MinSharedCommits: 4, MinRevs: 4, MinDegree: 0})
	if len(pairs) != 1 || pairs[0].Degree != 100 {
		t.Fatalf("got %+v, want one pair at 100%%", pairs)
	}
}

func TestCouplingThresholds(t *testing.T) {
	history := makeHistory(map[string]*git.FileChurn{
		"a.go": {
			Path:         "a.go",
			Commits:      10,
			CouplingRevs: 10,
			Authors:      map[string]struct{}{},
			CommitsWith:  map[string]int{"b.go": 3, "c.go": 8},
		},
		"b.go": {
			Path:         "b.go",
			Commits:      10,
			CouplingRevs: 10,
			Authors:      map[string]struct{}{},
			CommitsWith:  map[string]int{"a.go": 3},
		},
		"c.go": {
			Path:         "c.go",
			Commits:      10,
			CouplingRevs: 10,
			Authors:      map[string]struct{}{},
			CommitsWith:  map[string]int{"a.go": 8},
		},
	})

	// Default thresholds: min 5 shared, min 30% degree.
	// a-b: shared=3 < 5 → filtered. a-c: shared=8, degree=8/10*100=80% → passes.
	pairs := Coupling(history, DefaultCouplingOptions())
	if len(pairs) != 1 {
		t.Fatalf("got %d pairs, want 1 (a-c only)", len(pairs))
	}

	if pairs[0].FileA != "a.go" || pairs[0].FileB != "c.go" {
		if pairs[0].FileA != "c.go" || pairs[0].FileB != "a.go" {
			t.Errorf("pair = %s↔%s, want a.go↔c.go", pairs[0].FileA, pairs[0].FileB)
		}
	}
}

func TestCouplingNoSelfPair(t *testing.T) {
	history := makeHistory(map[string]*git.FileChurn{
		"a.go": {
			Path:         "a.go",
			Commits:      10,
			CouplingRevs: 10,
			Authors:      map[string]struct{}{},
			CommitsWith:  map[string]int{"a.go": 10},
		},
	})

	pairs := Coupling(history, CouplingOptions{MinSharedCommits: 1, MinDegree: 0})
	// A file shouldn't couple to itself (the collector skips same-file pairs,
	// but verify defensively).
	for _, p := range pairs {
		if p.FileA == p.FileB {
			t.Errorf("self-pair detected: %s", p.FileA)
		}
	}
}

func TestCouplingAcceptsSymmetricInput(t *testing.T) {
	// Histories built by hand may hold a pair in both directions; it must
	// still yield exactly one pair.
	history := makeHistory(map[string]*git.FileChurn{
		"a.go": {Path: "a.go", Commits: 10, CouplingRevs: 10, CommitsWith: map[string]int{"b.go": 10}},
		"b.go": {Path: "b.go", Commits: 10, CouplingRevs: 10, CommitsWith: map[string]int{"a.go": 10}},
	})

	pairs := Coupling(history, CouplingOptions{MinSharedCommits: 1, MinRevs: 1, MinDegree: 0})
	if len(pairs) != 1 || pairs[0].FileA != "a.go" || pairs[0].FileB != "b.go" {
		t.Errorf("got %+v, want one pair a.go↔b.go", pairs)
	}
}

func TestCouplingEmptyHistory(t *testing.T) {
	history := makeHistory(map[string]*git.FileChurn{})

	pairs := Coupling(history, DefaultCouplingOptions())
	if len(pairs) != 0 {
		t.Errorf("got %d pairs, want 0 for empty history", len(pairs))
	}
}

func TestCouplingMaxPairs(t *testing.T) {
	history := makeHistory(map[string]*git.FileChurn{
		"a.go": {
			Path:         "a.go",
			Commits:      10,
			CouplingRevs: 10,
			Authors:      map[string]struct{}{},
			CommitsWith:  map[string]int{"b.go": 10, "c.go": 8, "d.go": 6},
		},
		"b.go": {
			Path:         "b.go",
			Commits:      10,
			CouplingRevs: 10,
			Authors:      map[string]struct{}{},
			CommitsWith:  map[string]int{"a.go": 10},
		},
		"c.go": {
			Path:         "c.go",
			Commits:      10,
			CouplingRevs: 10,
			Authors:      map[string]struct{}{},
			CommitsWith:  map[string]int{"a.go": 8},
		},
		"d.go": {
			Path:         "d.go",
			Commits:      10,
			CouplingRevs: 10,
			Authors:      map[string]struct{}{},
			CommitsWith:  map[string]int{"a.go": 6},
		},
	})

	pairs := Coupling(history, CouplingOptions{MinSharedCommits: 1, MinDegree: 0, MaxPairs: 2})
	if len(pairs) != 2 {
		t.Fatalf("got %d pairs, want 2 (MaxPairs)", len(pairs))
	}

	// Top pair should be a-b (highest shared = highest degree).
	if pairs[0].SharedCommits < pairs[1].SharedCommits {
		t.Error("pairs not sorted by degree/shared descending")
	}
}

func TestCouplingSortOrder(t *testing.T) {
	history := makeHistory(map[string]*git.FileChurn{
		"a.go": {
			Path:         "a.go",
			Commits:      20,
			CouplingRevs: 20,
			Authors:      map[string]struct{}{},
			CommitsWith:  map[string]int{"b.go": 10, "c.go": 8},
		},
		"b.go": {
			Path:         "b.go",
			Commits:      20,
			CouplingRevs: 20,
			Authors:      map[string]struct{}{},
			CommitsWith:  map[string]int{"a.go": 10},
		},
		"c.go": {
			Path:         "c.go",
			Commits:      20,
			CouplingRevs: 20,
			Authors:      map[string]struct{}{},
			CommitsWith:  map[string]int{"a.go": 8},
		},
	})

	pairs := Coupling(history, CouplingOptions{MinSharedCommits: 1, MinDegree: 0})
	if len(pairs) != 2 {
		t.Fatalf("got %d pairs, want 2", len(pairs))
	}

	// a-b: degree = 10/ceil(20)*100 = 50%. a-c: degree = 8/ceil(20)*100 = 40%.
	// So a-b should come first.
	if pairs[0].Degree < pairs[1].Degree {
		t.Errorf("pairs not sorted by degree descending: %.1f before %.1f", pairs[0].Degree, pairs[1].Degree)
	}
}

func TestCouplingMissingFileInHistory(t *testing.T) {
	// CommitsWith references a file not in history.Files — should skip gracefully.
	history := makeHistory(map[string]*git.FileChurn{
		"a.go": {
			Path:         "a.go",
			Commits:      10,
			CouplingRevs: 10,
			Authors:      map[string]struct{}{},
			CommitsWith:  map[string]int{"ghost.go": 10},
		},
	})

	pairs := Coupling(history, CouplingOptions{MinSharedCommits: 1, MinDegree: 0})
	if len(pairs) != 0 {
		t.Errorf("got %d pairs, want 0 (ghost.go not in history)", len(pairs))
	}
}

func TestParseSortOrder(t *testing.T) {
	cases := map[string]SortOrder{
		"hotspot":    SortHotspot,
		"stable":     SortStable,
		"churn":      SortChurn,
		"commits":    SortCommits,
		"complexity": SortComplexity,
		"cyclomatic": SortComplexity,
		"age":        SortAge,
		"old":        SortAge,
		"stale":      SortAge,
		"unknown":    SortHotspot, // default
	}
	for in, want := range cases {
		if got := ParseSortOrder(in); got != want {
			t.Errorf("ParseSortOrder(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestSortStable(t *testing.T) {
	now := time.Date(2026, 8, 10, 0, 0, 0, 0, time.UTC)
	results := []Result{
		{Path: "hot.go", Hotspot: 0.9, Commits: 100, Churn: 5000, Cyclomatic: 50, LastTouch: now},
		{Path: "stable.go", Hotspot: 0.01, Commits: 1, Churn: 10, Cyclomatic: 2, LastTouch: now.AddDate(-1, 0, 0)},
		{Path: "mid.go", Hotspot: 0.1, Commits: 10, Churn: 500, Cyclomatic: 10, LastTouch: now.AddDate(0, -6, 0)},
	}

	Sort(results, SortStable, now)
	// Stable sort: lowest hotspot first
	if results[0].Path != "stable.go" {
		t.Errorf("stable sort top = %s, want stable.go", results[0].Path)
	}
}

func TestSortAge(t *testing.T) {
	now := time.Date(2026, 8, 10, 0, 0, 0, 0, time.UTC)
	old := now.AddDate(-2, 0, 0)
	recent := now.AddDate(0, 0, -7)
	results := []Result{
		{Path: "recent.go", LastTouch: recent},
		{Path: "old.go", LastTouch: old},
		{Path: "unknown.go", LastTouch: time.Time{}},
	}

	Sort(results, SortAge, now)
	// Age sort: oldest first
	if results[0].Path != "old.go" {
		t.Errorf("age sort top = %s, want old.go", results[0].Path)
	}
	// Unknown time should sort last
	if results[len(results)-1].Path != "unknown.go" {
		t.Errorf("age sort bottom = %s, want unknown.go", results[len(results)-1].Path)
	}
}

func TestSortChurnAndCommits(t *testing.T) {
	now := time.Date(2026, 8, 10, 0, 0, 0, 0, time.UTC)
	results := []Result{
		{Path: "a.go", Commits: 5, Churn: 100},
		{Path: "b.go", Commits: 50, Churn: 50},
		{Path: "c.go", Commits: 10, Churn: 1000},
	}

	Sort(results, SortChurn, now)

	if results[0].Path != "c.go" {
		t.Errorf("churn sort top = %s, want c.go", results[0].Path)
	}

	// Reset and sort by commits
	results = []Result{
		{Path: "a.go", Commits: 5, Churn: 100},
		{Path: "b.go", Commits: 50, Churn: 50},
		{Path: "c.go", Commits: 10, Churn: 1000},
	}
	Sort(results, SortCommits, now)

	if results[0].Path != "b.go" {
		t.Errorf("commits sort top = %s, want b.go", results[0].Path)
	}
}

func TestScoreIgnoresBurstPattern(t *testing.T) {
	// Two files with identical complexity and churn differ only in when they
	// were touched. Recency is the churn metric's job (--recency), so the
	// score must not apply a second, unconfigurable decay.
	now := time.Date(2026, 8, 10, 0, 0, 0, 0, time.UTC)

	burst := time.Date(2026, 8, 7, 12, 0, 0, 0, time.UTC)

	history := makeHistory(map[string]*git.FileChurn{
		"burst.go":  {Path: "burst.go", Commits: 8, Weighted: 300, FirstTouch: burst, LastTouch: burst},
		"active.go": {Path: "active.go", Commits: 8, Weighted: 300, FirstTouch: now.AddDate(0, -2, 0), LastTouch: now},
	})
	cx := map[string]complexity.FileComplexity{
		"burst.go":  {Cyclomatic: 20},
		"active.go": {Cyclomatic: 20},
	}

	results := Score(history, cx, ScoreOptions{})

	if len(results) != 2 || results[0].Hotspot != 1 || results[1].Hotspot != 1 {
		t.Errorf("want both files at 1.0, got %+v", results)
	}
}

func TestResultAgeDays(t *testing.T) {
	now := time.Date(2026, 8, 10, 0, 0, 0, 0, time.UTC)

	r := Result{LastTouch: now.AddDate(0, 0, -30)}
	if got := r.AgeDays(now); got < 29 || got > 31 {
		t.Errorf("AgeDays = %d, want ~30", got)
	}

	// Zero time returns MaxInt32 (unknown age, not "fresh")
	r2 := Result{}
	if got := r2.AgeDays(now); got != math.MaxInt32 {
		t.Errorf("AgeDays with zero time = %d, want math.MaxInt32", got)
	}
}

func BenchmarkScore(b *testing.B) {
	files := make(map[string]*git.FileChurn)
	cx := make(map[string]complexity.FileComplexity)

	for i := range 1000 {
		path := fmt.Sprintf("file%d.go", i)
		files[path] = &git.FileChurn{
			Path:     path,
			Commits:  i%20 + 1,
			Added:    i * 10,
			Deleted:  i * 5,
			Weighted: float64(i),
			Authors:  map[string]struct{}{"A": {}},
		}
		cx[path] = complexity.FileComplexity{Cyclomatic: i%30 + 1}
	}

	history := &git.History{Files: files}

	b.ResetTimer()

	for b.Loop() {
		Score(history, cx, ScoreOptions{Complexity: MetricCyclomatic, Churn: ChurnWeighted})
	}
}

func TestScoreAlwaysInUnitInterval(t *testing.T) {
	t.Parallel()

	for _, fileCount := range []int{1, 5, 10, 50, 100} {
		files := make(map[string]*git.FileChurn)
		cx := make(map[string]complexity.FileComplexity)

		for i := range fileCount {
			path := fmt.Sprintf("file%d.go", i)
			files[path] = &git.FileChurn{
				Path:    path,
				Commits: i + 1,
				Added:   i * 10,
				Deleted: i * 5,
			}
			cx[path] = complexity.FileComplexity{Cyclomatic: i%30 + 1}
		}

		results := Score(&git.History{Files: files}, cx, ScoreOptions{})

		for _, r := range results {
			if r.Hotspot < 0 || r.Hotspot > 1 {
				t.Errorf("fileCount=%d: score %f for %s outside [0,1]", fileCount, r.Hotspot, r.Path)
			}
		}
	}
}

func TestRankFunctions(t *testing.T) {
	t.Parallel()

	results := []Result{
		{Path: "a.go", Cyclomatic: 10, Hotspot: 0.5},
		{Path: "b.go", Cyclomatic: 5, Hotspot: 0.3},
	}
	complexities := map[string]complexity.FileComplexity{
		"a.go": {
			Cyclomatic: 10,
			Functions: []complexity.FuncComplexity{
				{Name: "simpleFunc", Cyclomatic: 2, LineCount: 10, StartLine: 1},
				{Name: "complexFunc", Cyclomatic: 8, LineCount: 50, StartLine: 11},
			},
		},
		"b.go": {
			Cyclomatic: 5,
			Functions: []complexity.FuncComplexity{
				{Name: "mediumFunc", Cyclomatic: 5, LineCount: 20, StartLine: 1},
			},
		},
	}

	funcs := RankFunctions(results, complexities, 0)

	if len(funcs) != 3 {
		t.Fatalf("got %d functions, want 3", len(funcs))
	}

	// Shares follow decision points (cyclomatic - 1), not raw cyclomatic:
	// complexFunc 0.5 × 7/8, mediumFunc 0.3 × 4/4, simpleFunc 0.5 × 1/8.
	wantHotspot := map[string]float64{"complexFunc": 0.4375, "mediumFunc": 0.3, "simpleFunc": 0.0625}

	for _, fn := range funcs {
		if diff := fn.Hotspot - wantHotspot[fn.Function]; diff > 1e-9 || diff < -1e-9 {
			t.Errorf("%s hotspot = %.6f, want %.6f", fn.Function, fn.Hotspot, wantHotspot[fn.Function])
		}
	}

	if funcs[0].Function != "complexFunc" || funcs[1].Function != "mediumFunc" || funcs[2].Function != "simpleFunc" {
		t.Errorf("order = %s, %s, %s", funcs[0].Function, funcs[1].Function, funcs[2].Function)
	}

	// Test topN limit.
	top2 := RankFunctions(results, complexities, 2)
	if len(top2) != 2 {
		t.Errorf("topN=2: got %d, want 2", len(top2))
	}
}

func TestRankFunctionsSharesSumToFileHotspot(t *testing.T) {
	t.Parallel()

	// A file of branch-free functions has cyclomatic 1: an equal split, not
	// 100% of the file score per function.
	results := []Result{{Path: "flat.go", Cyclomatic: 1, Hotspot: 0.8}, {Path: "mix.go", Cyclomatic: 4, Hotspot: 0.3}}
	complexities := map[string]complexity.FileComplexity{
		"flat.go": {Cyclomatic: 1, Functions: []complexity.FuncComplexity{
			{
				Name:       "a",
				Cyclomatic: 1,
			},
			{Name: "b", Cyclomatic: 1},
			{Name: "c", Cyclomatic: 1},
			{Name: "d", Cyclomatic: 1},
		}},
		"mix.go": {Cyclomatic: 4, Functions: []complexity.FuncComplexity{
			{Name: "x", Cyclomatic: 1}, {Name: "y", Cyclomatic: 2}, {Name: "z", Cyclomatic: 3},
		}},
	}

	sums := map[string]float64{}

	for _, fn := range RankFunctions(results, complexities, 0) {
		sums[fn.File] += fn.Hotspot
	}

	if diff := sums["flat.go"] - 0.8; diff > 1e-9 || diff < -1e-9 {
		t.Errorf("flat.go shares sum to %.6f, want 0.8", sums["flat.go"])
	}

	if diff := sums["mix.go"] - 0.3; diff > 1e-9 || diff < -1e-9 {
		t.Errorf("mix.go shares sum to %.6f, want 0.3", sums["mix.go"])
	}
}

func TestCouplingDegreeBounds(t *testing.T) {
	t.Parallel()

	files := make(map[string]*git.FileChurn)

	for i := range 10 {
		path := fmt.Sprintf("file%d.go", i)
		files[path] = &git.FileChurn{
			Path:         path,
			Commits:      10,
			CouplingRevs: 10,
			CommitsWith: map[string]int{
				fmt.Sprintf("file%d.go", (i+1)%10): 5,
			},
		}
	}

	pairs := Coupling(&git.History{Files: files}, CouplingOptions{
		MinSharedCommits: 1,
		MinDegree:        0,
	})

	for _, pair := range pairs {
		if pair.Degree < 0 || pair.Degree > 100 {
			t.Errorf("degree %f outside [0, 100] for %s <-> %s", pair.Degree, pair.FileA, pair.FileB)
		}
	}
}

func BenchmarkCoupling(b *testing.B) {
	files := make(map[string]*git.FileChurn)

	for i := range 100 {
		path := fmt.Sprintf("file%d.go", i)
		commitsWith := make(map[string]int)

		for j := range 10 {
			commitsWith[fmt.Sprintf("file%d.go", (i+j+1)%100)] = 5
		}

		files[path] = &git.FileChurn{
			Path:        path,
			Commits:     20,
			CommitsWith: commitsWith,
		}
	}

	history := &git.History{Files: files}

	b.ResetTimer()

	for b.Loop() {
		Coupling(history, CouplingOptions{
			MinSharedCommits: 3,
			MinDegree:        30,
		})
	}
}

func TestMaxFunctionHotspot(t *testing.T) {
	t.Parallel()

	if got := MaxFunctionHotspot(nil); got != 0 {
		t.Errorf("MaxFunctionHotspot(nil) = %v, want 0", got)
	}

	funcs := []FunctionResult{
		{Function: "a", Hotspot: 0.01},
		{Function: "b", Hotspot: 0.05},
		{Function: "c", Hotspot: 0.02},
	}

	if got := MaxFunctionHotspot(funcs); got != 0.05 {
		t.Errorf("MaxFunctionHotspot = %v, want 0.05", got)
	}
}
