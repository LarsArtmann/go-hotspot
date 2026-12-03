// Package git provides git history analysis for code hotspot detection.
// It collects per-file churn metrics, author attribution, and temporal coupling
// data from a git repository.
package git

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"math"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	apierrors "github.com/larsartmann/go-hotspot/internal/errors"
)

// commitPrefix marks the start of a git commit record in numstat output.
const commitPrefix = "@@@"

// FileChurn aggregates churn and author data for a single file path.
type FileChurn struct {
	Path       string
	Commits    int
	Added      int
	Deleted    int
	Weighted   float64 // recency-weighted churn (exponential decay)
	Authors    map[string]struct{}
	FirstTouch time.Time
	LastTouch  time.Time
	// CommitsWith tracks which other files were touched in the same commits,
	// for temporal coupling analysis. Maps co-changed file path → count.
	// Only pairs below the mega-commit guard are recorded, once per pair
	// (in the file with the lexicographically smaller path).
	CommitsWith map[string]int
	// CouplingRevs counts the commits that took part in coupling analysis;
	// mega-commits are excluded from numerator and denominator alike.
	CouplingRevs int
}

// Churn returns raw lines added plus lines deleted.
func (f FileChurn) Churn() int { return f.Added + f.Deleted }

// AuthorCount returns the number of distinct authors.
func (f FileChurn) AuthorCount() int { return len(f.Authors) }

// Options controls the git history window and recency decay.
type Options struct {
	Since       string  // git date spec (e.g. "1 year ago"); empty = all history
	Until       string  // git date spec; empty = no upper bound
	Branch      string  // git revision; empty = HEAD
	HalfLifeDay float64 // recency half-life in days; 0 = no decay (equal weight)
	// ExcludeMessage drops commits whose subject matches this regex from ALL
	// metrics: churn, coupling, commit counts, and the analysis window.
	// Machine-cadence commits (auto-commit daemons stamping "chore: auto-commit"
	// or the "Daemon: true" trailer era) otherwise dominate churn: at the
	// 2026-10-09 fleet measurement, 17% of overview's history was daemon noise.
	// nil = no filtering.
	ExcludeMessage *regexp.Regexp
}

// History bundles per-file churn data with window metadata.
type History struct {
	Files        map[string]*FileChurn
	TotalCommits int
	FirstCommit  time.Time
	LastCommit   time.Time
}

// Collect runs git log over the configured window and aggregates per-file stats.
// The ctx parameter allows cancellation of the underlying git process.
func Collect(ctx context.Context, opts Options, now time.Time) (*History, error) {
	// The subject rides along as a fourth |-separated field so
	// ExcludeMessage can drop machine-cadence commits at parse time.
	// parseCommitMarker splits with SplitN(..., 4), so pipes inside subjects
	// stay intact.
	// core.quotePath=false keeps non-ASCII paths readable; the few paths git
	// still quotes are unquoted by unquotePath. %aN is the mailmap-resolved
	// author name, so one person committing under two names counts once.
	args := []string{
		"-c", "core.quotePath=false",
		"log", "--numstat", "--no-merges", "-M",
		"--pretty=tformat:" + commitPrefix + "%H|%aI|%aN|%s",
	}
	if opts.Since != "" {
		args = append(args, "--since="+opts.Since)
	}

	if opts.Until != "" {
		args = append(args, "--until="+opts.Until)
	}

	if opts.Branch != "" {
		args = append(args, opts.Branch)
	}

	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")

	var stderr bytes.Buffer

	cmd.Stderr = &stderr

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, apierrors.GitFailure("git log pipe", err)
	}

	if err := cmd.Start(); err != nil {
		return nil, classifyGitError(err, stderr.String())
	}

	h := &History{Files: make(map[string]*FileChurn)}
	// History arrives newest first, so a rename teaches the resolver an alias
	// before the older commits that still use the pre-rename path appear.
	paths := newPathResolver()

	if err := parseNumStat(ctx, stdout, h, opts.HalfLifeDay, now, opts.ExcludeMessage, paths); err != nil {
		if waitErr := cmd.Wait(); waitErr != nil {
			return nil, classifyGitError(waitErr, stderr.String())
		}

		return nil, apierrors.GitFailure("git log parse", err)
	}

	if err := cmd.Wait(); err != nil {
		return nil, classifyGitError(err, stderr.String())
	}

	return h, nil
}

// parseNumStat reads git log --numstat output and populates History.
// Commits whose subject matches exclude (when non-nil) are dropped from
// every metric: churn, coupling, commit counts, and the analysis window.
func parseNumStat(
	ctx context.Context,
	r io.Reader,
	h *History,
	halfLife float64,
	now time.Time,
	exclude *regexp.Regexp,
	paths *pathResolver,
) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 1<<16), 1<<20)

	var (
		curDate         time.Time
		curAuthor       string
		curExcluded     bool
		changedInCommit []string
	)

	flush := func() {
		flushCoupling(h.Files, changedInCommit)

		changedInCommit = nil
	}

	for sc.Scan() {
		select {
		case <-ctx.Done():
			return apierrors.GitFailure("collect canceled", ctx.Err())
		default:
		}

		line := sc.Text()
		switch {
		case strings.HasPrefix(line, commitPrefix):
			if changedInCommit != nil {
				flush()
			}

			var subject string

			curAuthor, curDate, subject = parseCommitMarker(line)
			curExcluded = exclude != nil && exclude.MatchString(subject)
			if !curExcluded {
				h.TotalCommits++
				h.extendWindow(curDate)
			}
		case line == "":
			if changedInCommit != nil {
				flush()
			}

			continue
		case curExcluded:
			// numstat rows of an excluded commit: drop them
		default:
			file := applyNumStatLine(line, h.Files, curAuthor, curDate, halfLife, now, paths)
			if file != "" {
				changedInCommit = append(changedInCommit, file)
			}
		}
	}

	if changedInCommit != nil {
		flush()
	}

	if err := sc.Err(); err != nil {
		return apierrors.GitFailure("scan numstat output", err)
	}

	return nil
}

// maxCouplingFiles excludes mega-commits (mass renames, formatting sweeps)
// from coupling analysis: their co-change signal is noise.
const maxCouplingFiles = 30

// flushCoupling records co-change counts for one commit's files. Mega-commits
// (more than maxCouplingFiles files) are excluded from coupling analysis
// entirely, so the revision counts used by the coupling degree only include
// commits whose co-changes could be observed.
func flushCoupling(files map[string]*FileChurn, changed []string) {
	if len(changed) > maxCouplingFiles {
		return
	}

	for _, a := range changed {
		if fa := files[a]; fa != nil {
			fa.CouplingRevs++
		}
	}

	for i, a := range changed {
		fa := files[a]
		if fa == nil {
			continue
		}

		for _, b := range changed[i+1:] {
			fb := files[b]
			if fb == nil {
				continue
			}

			if a < b {
				fa.CommitsWith[b]++
			} else {
				fb.CommitsWith[a]++
			}
		}
	}
}

// classifyGitError inspects the cause and stderr to pick the most specific
// error code, then wraps as an Infrastructure error. The stderr is used for
// classification only — the user sees the MessageTemplate (What/Why/Fix/WayOut)
// registered for the chosen code.
func classifyGitError(cause error, stderr string) error {
	stderr = strings.TrimSpace(stderr)

	switch {
	case errors.Is(cause, exec.ErrNotFound):
		return apierrors.GitNotInstalled(cause)
	case strings.Contains(stderr, "not a git repository"):
		return apierrors.GitNotARepo(cause)
	case strings.Contains(stderr, "ambiguous argument"):
		return apierrors.GitBadRevision(cause)
	case strings.Contains(stderr, "no commits"),
		strings.Contains(stderr, "does not have any commits"):
		return apierrors.GitNoCommits(cause)
	default:
		return apierrors.GitFailure("git log", cause)
	}
}

// ResolveTag returns the author date of the given git ref (tag, branch, or hash)
// in ISO 8601 format, suitable for use as a --since value.
func ResolveTag(ctx context.Context, ref string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", "log", "-1", "--format=%aI", ref)

	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	output, err := cmd.Output()
	if err != nil {
		return "", classifyGitError(err, stderr.String())
	}

	return strings.TrimSpace(string(output)), nil
}

// extendWindow widens the first/last commit timestamps.
func (h *History) extendWindow(t time.Time) {
	if t.IsZero() {
		return
	}

	if h.FirstCommit.IsZero() || t.Before(h.FirstCommit) {
		h.FirstCommit = t
	}

	if t.After(h.LastCommit) {
		h.LastCommit = t
	}
}

// parseCommitMarker extracts date from a "@@@hash|date|author" line.
func parseCommitMarker(line string) (string, time.Time, string) {
	body := strings.TrimPrefix(line, commitPrefix)

	parts := strings.SplitN(body, "|", 4)
	if len(parts) < 3 {
		return "", time.Time{}, ""
	}

	subject := ""
	if len(parts) == 4 {
		subject = parts[3]
	}

	t, err := time.Parse(time.RFC3339, parts[1])
	if err != nil {
		return parts[2], time.Time{}, subject
	}

	return parts[2], t, subject
}

// applyNumStatLine parses an "added\tdeleted\tpath" line and folds it into stats.
// Returns the normalized file path (or "" if unparsable).
func applyNumStatLine(
	line string,
	files map[string]*FileChurn,
	author string,
	date time.Time,
	halfLife float64,
	now time.Time,
	paths *pathResolver,
) string {
	add, del, file, ok := splitNumStat(line)
	if !ok {
		return ""
	}

	previous, current := parseRename(unquotePath(file))
	file = paths.noteRename(previous, current)

	fc := files[file]
	if fc == nil {
		fc = &FileChurn{Path: file, Authors: make(map[string]struct{}), CommitsWith: make(map[string]int)}
		files[file] = fc
	}

	fc.Commits++
	fc.Added += add
	fc.Deleted += del

	fc.Weighted += recencyWeight(float64(add+del), date, halfLife, now)
	if author != "" {
		fc.Authors[author] = struct{}{}
	}

	if (fc.FirstTouch.IsZero() || date.Before(fc.FirstTouch)) && !date.IsZero() {
		fc.FirstTouch = date
	}

	if date.After(fc.LastTouch) {
		fc.LastTouch = date
	}

	return file
}

// recencyWeight applies exponential decay to a churn delta.
// A half-life of 180 days means a change 6 months ago contributes half the
// weight of a change today.
func recencyWeight(raw float64, date time.Time, halfLifeDays float64, now time.Time) float64 {
	if halfLifeDays <= 0 {
		return raw
	}

	ageDays := now.Sub(date).Hours() / 24
	if ageDays < 0 {
		ageDays = 0 // clock skew: clamp to full weight
	}

	return raw * math.Pow(0.5, ageDays/halfLifeDays)
}

// splitNumStat parses an "added\tdeleted\tpath" line.
func splitNumStat(line string) (int, int, string, bool) {
	parts := strings.Split(line, "\t")
	if len(parts) != 3 {
		return 0, 0, "", false
	}

	a, errA := strconv.Atoi(parts[0])

	d, errD := strconv.Atoi(parts[1])
	if errA != nil || errD != nil {
		return 0, 0, "", false
	}

	return a, d, parts[2], true
}

// Root returns the absolute working-tree root of the repository that owns dir.
func Root(ctx context.Context, dir string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "--show-toplevel")
	cmd.Env = append(os.Environ(), "LC_ALL=C")

	var stderr bytes.Buffer

	cmd.Stderr = &stderr

	output, err := cmd.Output()
	if err != nil {
		return "", classifyGitError(err, stderr.String())
	}

	return strings.TrimSpace(string(output)), nil
}

// pathResolver maps every historical name of a file onto its newest name by
// following rename chains (a → b → c attributes commits to a, b and c alike
// to c). Git log is read newest first, so an alias is known before any older
// commit that uses it shows up.
type pathResolver struct {
	aliases map[string]string
}

func newPathResolver() *pathResolver {
	return &pathResolver{aliases: make(map[string]string)}
}

// maxRenameChain bounds alias following so a cyclic history cannot loop.
const maxRenameChain = 1000

// current follows the recorded aliases to the newest known name of path.
func (r *pathResolver) current(path string) string {
	for range maxRenameChain {
		next, ok := r.aliases[path]
		if !ok {
			return path
		}

		path = next
	}

	return path
}

// noteRename remembers that previous was renamed to renamedTo (empty = no rename)
// and returns the newest known name of the file.
func (r *pathResolver) noteRename(previous, renamedTo string) string {
	target := r.current(renamedTo)
	if previous != "" && previous != target {
		r.aliases[previous] = target
	}

	return target
}

// unquotePath removes git's C-style quoting (used for paths with quotes or
// control characters even under core.quotePath=false).
func unquotePath(path string) string {
	if !strings.HasPrefix(path, `"`) {
		return path
	}

	if unquoted, err := strconv.Unquote(path); err == nil {
		return unquoted
	}

	return path
}

// parseRename splits git's rename notation into the pre- and post-rename
// path. Handles both brace form (prefix/{old => new}suffix) and simple form
// (old => new). A path without a rename yields an empty old path.
func parseRename(path string) (string, string) {
	if !strings.Contains(path, "=>") {
		return "", path
	}

	// Brace form: prefix/{old => new}suffix
	if leftBrace := strings.Index(path, "{"); leftBrace >= 0 {
		rest := path[leftBrace:]

		if rightBrace := strings.Index(rest, "}"); rightBrace > 0 {
			inner := rest[1:rightBrace]

			if before, after, ok := strings.Cut(inner, "=>"); ok {
				return path[:leftBrace] + strings.TrimSpace(before),
					path[:leftBrace] + strings.TrimSpace(after) + path[leftBrace+rightBrace+1:]
			}
		}
	}

	// Simple form: old => new
	before, after, _ := strings.Cut(path, "=>")

	return strings.TrimSpace(before), strings.TrimSpace(after)
}

// normalizeRename returns the post-rename path of a git rename notation.
func normalizeRename(path string) string {
	_, current := parseRename(path)

	return current
}
