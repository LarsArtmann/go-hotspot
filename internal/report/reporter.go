// Package report renders hotspot analysis results in multiple output formats.
package report

import (
	"encoding/csv"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/larsartmann/go-hotspot/internal/errors"
	"github.com/larsartmann/go-hotspot/internal/hotspot"
)

// Format selects the output rendering style.
type Format int

const (
	FormatTable Format = iota
	FormatMarkdown
	FormatCSV
	FormatJSON
	FormatDOT
	FormatMermaid
	FormatD2
)

// ParseFormat maps a flag string to a Format.
func ParseFormat(s string) Format {
	switch strings.ToLower(s) {
	case "markdown", "md":
		return FormatMarkdown
	case "csv":
		return FormatCSV
	case "json":
		return FormatJSON
	case "dot", "graphviz":
		return FormatDOT
	case "mermaid":
		return FormatMermaid
	case "d2":
		return FormatD2
	default:
		return FormatTable
	}
}

// Summary holds metadata for the report header.
type Summary struct {
	FirstCommit  time.Time
	LastCommit   time.Time
	TotalCommits int
	TotalFiles   int
	HalfLifeDays float64
	SortLabel    string // human-readable sort mode label
	NoHeader     bool   // suppress text header (table/markdown only)
}

// Render writes the full report in the specified format.
//
// funcs is the function-level ranking produced by --functions. It is only
// embedded in the JSON output (as a "functions" array); the other formats
// append a separate Top Functions section via RenderFunctions. Passing nil or
// an empty slice emits nothing.
//
// insights is the actionable-findings section produced by hotspot.Insights.
// It renders in table, markdown, and JSON; CSV and the graph formats have no
// insight representation. Passing nil or an empty slice emits nothing.
func Render(
	w io.Writer,
	results []hotspot.Result,
	couplings []hotspot.CouplingPair,
	summary Summary,
	format Format,
	topN int,
	funcs []hotspot.FunctionResult,
	insights []hotspot.Insight,
) error {
	limited := results
	if topN > 0 && topN < len(results) {
		limited = results[:topN]
	}

	switch format {
	case FormatJSON:
		return renderJSONReport(w, limited, couplings, summary, funcs, insights)
	case FormatCSV:
		return renderCSVReport(w, limited)
	case FormatDOT:
		return renderCouplingDOT(w, couplings)
	case FormatMermaid:
		return renderCouplingMermaid(w, couplings)
	case FormatD2:
		return renderCouplingD2(w, couplings)
	case FormatMarkdown:
		return renderMarkdownReport(w, limited, couplings, summary, insights)
	default:
		return renderTableReport(w, limited, couplings, summary, insights)
	}
}

// RenderFunctions writes the function-level hotspot ranking in the specified
// format. It is called after Render when the --functions flag is set and the
// output format is non-JSON.
//
// JSON output embeds functions inside the main report via Render's funcs
// parameter — calling RenderFunctions with FormatJSON is a no-op.
// DOT, Mermaid, and D2 are graph formats with no function representation —
// they also no-op. An empty slice produces no output in all formats.
func RenderFunctions(w io.Writer, funcs []hotspot.FunctionResult, format Format) error {
	if len(funcs) == 0 || format == FormatJSON || format == FormatDOT || format == FormatMermaid || format == FormatD2 {
		return nil
	}

	switch format {
	case FormatCSV:
		if err := renderFunctionsCSV(w, funcs); err != nil {
			return errors.ReportRender("render function CSV", err)
		}
	case FormatMarkdown:
		if err := renderFunctionsMarkdown(w, funcs); err != nil {
			return errors.ReportRender("render function markdown", err)
		}
	default:
		if err := renderFunctionsTable(w, funcs); err != nil {
			return errors.ReportRender("render function table", err)
		}
	}

	return nil
}

func renderJSONReport(
	w io.Writer,
	results []hotspot.Result,
	couplings []hotspot.CouplingPair,
	summary Summary,
	funcs []hotspot.FunctionResult,
	insights []hotspot.Insight,
) error {
	if err := renderJSON(w, results, couplings, summary, funcs, insights); err != nil {
		return errors.ReportRender("render JSON", err)
	}

	return nil
}

func renderCSVReport(w io.Writer, results []hotspot.Result) error {
	if err := renderCSV(w, results); err != nil {
		return errors.ReportRender("render CSV", err)
	}

	return nil
}

func renderMarkdownReport(
	w io.Writer,
	results []hotspot.Result,
	couplings []hotspot.CouplingPair,
	summary Summary,
	insights []hotspot.Insight,
) error {
	if err := writeHeader(w, summary); err != nil {
		return errors.ReportRender("write header", err)
	}

	if err := renderMarkdown(w, results); err != nil {
		return errors.ReportRender("render markdown", err)
	}

	if len(couplings) > 0 {
		if err := renderCouplingMarkdown(w, couplings); err != nil {
			return errors.ReportRender("render coupling markdown", err)
		}
	}

	if len(insights) > 0 {
		if err := renderInsightsMarkdown(w, insights); err != nil {
			return errors.ReportRender("render insights markdown", err)
		}
	}

	return nil
}

func renderTableReport(
	w io.Writer,
	results []hotspot.Result,
	couplings []hotspot.CouplingPair,
	summary Summary,
	insights []hotspot.Insight,
) error {
	if err := writeHeader(w, summary); err != nil {
		return errors.ReportRender("write header", err)
	}

	if err := renderTable(w, results); err != nil {
		return errors.ReportRender("render table", err)
	}

	if len(couplings) > 0 {
		if err := renderCouplingTable(w, couplings); err != nil {
			return errors.ReportRender("render coupling table", err)
		}
	}

	if len(insights) > 0 {
		if err := renderInsightsTable(w, insights); err != nil {
			return errors.ReportRender("render insights table", err)
		}
	}

	return nil
}

func writeHeader(w io.Writer, s Summary) error {
	if s.NoHeader {
		return nil
	}

	var b strings.Builder

	sep := strings.Repeat("─", 60)
	b.WriteString(sep)
	b.WriteByte('\n')
	b.WriteString(" go-hotspot — code complexity × churn analysis\n")
	b.WriteString(sep)
	b.WriteByte('\n')

	if !s.FirstCommit.IsZero() {
		fmt.Fprintf(&b, " window:    %s → %s\n", s.FirstCommit.Format("2006-01-02"), s.LastCommit.Format("2006-01-02"))
	}

	fmt.Fprintf(&b, " commits:   %d\n", s.TotalCommits)
	fmt.Fprintf(&b, " files:     %d\n", s.TotalFiles)

	if s.HalfLifeDays > 0 {
		fmt.Fprintf(&b, " recency:   %.0f-day half-life\n", s.HalfLifeDays)
	}

	if s.SortLabel != "" && s.SortLabel != "hotspot" {
		fmt.Fprintf(&b, " sort:      %s\n", s.SortLabel)
	}

	b.WriteString("\n")
	_, err := io.WriteString(w, b.String())

	return err
}

func renderTable(w io.Writer, results []hotspot.Result) error {
	// art-dupl:accept empty-input guards intentionally parallel one per output format with format-specific wording
	if len(results) == 0 {
		_, err := io.WriteString(w, "(no files match the current filters)\n")

		return err
	}

	maxScore := hotspot.MaxHotspot(results)

	var buf strings.Builder

	tw := tabwriter.NewWriter(&buf, 0, 0, 2, ' ', 0)
	if _, err := io.WriteString(
		tw,
		"RANK\tPATH\tLANG\tCOMMITS\tCHURN\tAUTHORS\tCYC\tSLOC\tLAST\tSCORE\tRISK\n",
	); err != nil {
		return err
	}

	for i, r := range results {
		risk := hotspot.RiskBand(r.Hotspot, maxScore)

		row := fmt.Sprintf("%d\t%s\t%s\t%d\t%d\t%s\t%d\t%d\t%s\t%s\t%s\n",
			i+1, truncPath(r.Path, 45), r.Language,
			r.Commits, r.Churn, fmtAuthors(r.AuthorNames), r.Cyclomatic, r.SLOC,
			lastTouch(r.LastTouch), fmtScoreRel(r.Hotspot, maxScore), risk)
		if _, err := io.WriteString(tw, row); err != nil {
			return err
		}
	}

	if err := tw.Flush(); err != nil {
		return err
	}

	_, err := io.WriteString(w, buf.String())

	return err
}

func renderMarkdown(w io.Writer, results []hotspot.Result) error {
	// art-dupl:accept empty-input guards intentionally parallel one per output format with format-specific wording
	if len(results) == 0 {
		_, err := io.WriteString(w, "_(no files match the current filters)_\n")

		return err
	}

	maxScore := hotspot.MaxHotspot(results)

	var b strings.Builder
	b.WriteString("| # | Path | Lang | Commits | Churn | Authors | Cyc | SLOC | Score | Risk |\n")
	b.WriteString("|--:|:--|:--|--:|--:|--:|--:|--:|--:|:--|\n")

	for i, r := range results {
		risk := hotspot.RiskBand(r.Hotspot, maxScore)
		fmt.Fprintf(&b, "| %d | `%s` | %s | %d | %d | %s | %d | %d | %s | %s |\n",
			i+1, r.Path, r.Language, r.Commits, r.Churn, fmtAuthors(r.AuthorNames),
			r.Cyclomatic, r.SLOC, fmtScoreRel(r.Hotspot, maxScore), risk)
	}

	_, err := io.WriteString(w, b.String())

	return err
}

func renderCSV(w io.Writer, results []hotspot.Result) error {
	var buf strings.Builder

	cw := csv.NewWriter(&buf)
	if err := cw.Write(
		[]string{
			"path",
			"language",
			"commits",
			"added",
			"deleted",
			"churn",
			"weighted",
			"authors",
			"author_names",
			"cyclomatic",
			"sloc",
			"indentation",
			"last_touch",
			"hotspot",
			"risk",
		},
	); err != nil {
		return err
	}

	maxScore := hotspot.MaxHotspot(results)

	for _, r := range results {
		if err := cw.Write([]string{
			r.Path, r.Language,
			strconv.Itoa(r.Commits),
			strconv.Itoa(r.Added),
			strconv.Itoa(r.Deleted),
			strconv.Itoa(r.Churn),
			strconv.FormatFloat(r.Weighted, 'f', 1, 64),
			strconv.Itoa(r.Authors),
			strings.Join(r.AuthorNames, ";"),
			strconv.Itoa(r.Cyclomatic),
			strconv.Itoa(r.SLOC),
			strconv.Itoa(r.Indentation),
			lastTouch(r.LastTouch),
			strconv.FormatFloat(r.Hotspot, 'f', 6, 64),
			hotspot.RiskBand(r.Hotspot, maxScore),
		}); err != nil {
			return err
		}
	}

	return flushCSV(w, cw, &buf)
}

func renderCouplingTable(w io.Writer, pairs []hotspot.CouplingPair) error {
	if _, err := io.WriteString(w, "\n─ temporal coupling (files that change together) ─\n\n"); err != nil {
		return err
	}

	var buf strings.Builder

	tw := tabwriter.NewWriter(&buf, 0, 0, 2, ' ', 0)
	if _, err := io.WriteString(tw, "FILE A\tFILE B\tSHARED\tDEGREE\n"); err != nil {
		return err
	}

	for _, p := range pairs {
		row := fmt.Sprintf("%s\t%s\t%d\t%.0f%%\n",
			truncPath(p.FileA, 35), truncPath(p.FileB, 35), p.SharedCommits, p.Degree)
		if _, err := io.WriteString(tw, row); err != nil {
			return err
		}
	}

	if err := tw.Flush(); err != nil {
		return err
	}

	_, err := io.WriteString(w, buf.String())

	return err
}

func renderCouplingMarkdown(w io.Writer, pairs []hotspot.CouplingPair) error {
	var b strings.Builder
	b.WriteString("\n## Temporal Coupling\n\n")
	b.WriteString("| File A | File B | Shared | Degree |\n")
	b.WriteString("|:--|:--|--:|--:|\n")

	for _, p := range pairs {
		fmt.Fprintf(&b, "| `%s` | `%s` | %d | %.0f%% |\n",
			p.FileA, p.FileB, p.SharedCommits, p.Degree)
	}

	_, err := io.WriteString(w, b.String())

	return err
}

// maxDisplayedInsightFiles caps how many file paths render per insight in
// human formats; JSON always carries the full list for machine consumers.
const maxDisplayedInsightFiles = 5

// formatInsightFiles renders a file list for display, collapsing long lists
// to the first maxDisplayedInsightFiles entries plus a "+N more" suffix. When
// quote is true each path is wrapped in backticks (markdown style). JSON
// always carries the full list for machine consumers.
func formatInsightFiles(files []string, quote bool) string {
	shown, more := files, 0
	if len(files) > maxDisplayedInsightFiles {
		shown, more = files[:maxDisplayedInsightFiles], len(files)-maxDisplayedInsightFiles
	}

	var b strings.Builder

	for i, f := range shown {
		if i > 0 {
			b.WriteString(", ")
		}

		if quote {
			b.WriteString("`" + f + "`")
		} else {
			b.WriteString(f)
		}
	}

	if more > 0 {
		fmt.Fprintf(&b, " … +%d more", more)
	}

	return b.String()
}

// renderInsightsTable writes the actionable-insights section for terminal output.
func renderInsightsTable(w io.Writer, insights []hotspot.Insight) error {
	if _, err := io.WriteString(w, "\n─ insights ─\n\n"); err != nil {
		return err
	}

	var b strings.Builder

	for _, in := range insights {
		fmt.Fprintf(&b, "[%s] %s\n", in.Severity, in.Title)
		fmt.Fprintf(&b, "        %s\n", in.Detail)

		if len(in.Files) > 0 {
			fmt.Fprintf(&b, "        files: %s\n", formatInsightFiles(in.Files, false))
		}

		b.WriteByte('\n')
	}

	_, err := io.WriteString(w, b.String())

	return err
}

// renderInsightsMarkdown writes the actionable-insights section as markdown.
func renderInsightsMarkdown(w io.Writer, insights []hotspot.Insight) error {
	var b strings.Builder

	b.WriteString("\n## Insights\n\n")

	for _, in := range insights {
		fmt.Fprintf(&b, "- **[%s]** %s\n", in.Severity, in.Title)
		fmt.Fprintf(&b, "  %s\n", in.Detail)

		if len(in.Files) > 0 {
			fmt.Fprintf(&b, "  Files: %s\n", formatInsightFiles(in.Files, true))
		}
	}

	_, err := io.WriteString(w, b.String())

	return err
}

func renderFunctionsTable(w io.Writer, funcs []hotspot.FunctionResult) error {
	var buf strings.Builder

	buf.WriteString("\nTop Functions by Hotspot Score\n")
	buf.WriteString(strings.Repeat("─", 60))
	buf.WriteByte('\n')

	maxFunc := hotspot.MaxFunctionHotspot(funcs)

	tw := tabwriter.NewWriter(&buf, 0, 0, 2, ' ', 0)
	if _, err := io.WriteString(tw, "SCORE\tCYC\tLINES\tFUNCTION\tFILE\n"); err != nil {
		return err
	}

	for _, fn := range funcs {
		row := fmt.Sprintf("%s\t%d\t%d\t%s\t%s\n",
			fmtScoreRel(fn.Hotspot, maxFunc), fn.Cyclomatic, fn.LineCount, fn.Function, truncPath(fn.File, 45))
		if _, err := io.WriteString(tw, row); err != nil {
			return err
		}
	}

	if err := tw.Flush(); err != nil {
		return err
	}

	_, err := io.WriteString(w, buf.String())

	return err
}

func renderFunctionsMarkdown(w io.Writer, funcs []hotspot.FunctionResult) error {
	var b strings.Builder

	b.WriteString("\n## Top Functions by Hotspot Score\n\n")
	b.WriteString("| Score | Cyc | Lines | Function | File |\n")
	b.WriteString("|--:|--:|--:|:--|:--|\n")

	maxFunc := hotspot.MaxFunctionHotspot(funcs)

	for _, fn := range funcs {
		fmt.Fprintf(&b, "| %s | %d | %d | `%s` | `%s` |\n",
			fmtScoreRel(fn.Hotspot, maxFunc), fn.Cyclomatic, fn.LineCount, fn.Function, fn.File)
	}

	_, err := io.WriteString(w, b.String())

	return err
}

// flushCSV flushes the CSV writer and writes the buffered output to w,
// surfacing flush and write errors.
func flushCSV(w io.Writer, cw *csv.Writer, buf *strings.Builder) error {
	cw.Flush()

	if err := cw.Error(); err != nil {
		return err
	}

	_, err := io.WriteString(w, buf.String())

	return err
}

func renderFunctionsCSV(w io.Writer, funcs []hotspot.FunctionResult) error {
	var buf strings.Builder

	cw := csv.NewWriter(&buf)

	if err := cw.Write([]string{"file", "function", "cyclomatic", "line_count", "start_line", "hotspot"}); err != nil {
		return err
	}

	for _, fn := range funcs {
		if err := cw.Write([]string{
			fn.File, fn.Function,
			strconv.Itoa(fn.Cyclomatic),
			strconv.Itoa(fn.LineCount),
			strconv.Itoa(fn.StartLine),
			strconv.FormatFloat(fn.Hotspot, 'f', 6, 64),
		}); err != nil {
			return err
		}
	}

	return flushCSV(w, cw, &buf)
}

type jsonReport struct {
	// SchemaVersion pins the wire contract for downstream consumers (overview
	// decodes this report as its hotspot source). Bump on ANY breaking shape
	// change: renamed/removed fields, type changes, semantic redefinitions.
	// Purely additive fields keep the version.
	SchemaVersion int `json:"schema_version"` // always 1
	Summary       struct {
		FirstCommit  string  `json:"first_commit"`
		LastCommit   string  `json:"last_commit"`
		TotalCommits int     `json:"total_commits"`
		TotalFiles   int     `json:"total_files"`
		HalfLifeDays float64 `json:"half_life_days,omitzero"`
	} `json:"summary"`
	Hotspots  []jsonHotspot  `json:"hotspots"`
	Couplings []jsonCoupling `json:"couplings,omitempty"`
	Functions []jsonFunction `json:"functions,omitempty"`
	Insights  []jsonInsight  `json:"insights,omitempty"`
}

type jsonHotspot struct {
	Path        string   `json:"path"`
	Language    string   `json:"language"`
	Commits     int      `json:"commits"`
	Added       int      `json:"added"`
	Deleted     int      `json:"deleted"`
	Churn       int      `json:"churn"`
	Weighted    float64  `json:"weighted_churn"`
	Authors     int      `json:"authors"`
	AuthorNames []string `json:"author_names"`
	Cyclomatic  int      `json:"cyclomatic"`
	SLOC        int      `json:"sloc"`
	Indentation int      `json:"indentation"`
	LastTouch   string   `json:"last_touch,omitempty"`
	Hotspot     float64  `json:"hotspot"`
	Risk        string   `json:"risk"`
	// TrendFactor is always 1 since the churn trend factor was removed from
	// the score; the field stays so schema-1 consumers keep decoding.
	TrendFactor float64 `json:"trend_factor"`
}

type jsonCoupling struct {
	FileA         string  `json:"file_a"`
	FileB         string  `json:"file_b"`
	SharedCommits int     `json:"shared_commits"`
	Degree        float64 `json:"degree"`
}

// jsonFunction is the function-level hotspot DTO emitted under the
// "functions" key of the JSON report. It mirrors hotspot.FunctionResult so
// downstream consumers can sort and filter without depending on the internal
// type's field order or names.
type jsonFunction struct {
	File       string  `json:"file"`
	Function   string  `json:"function"`
	Cyclomatic int     `json:"cyclomatic"`
	LineCount  int     `json:"line_count"`
	StartLine  int     `json:"start_line"`
	Hotspot    float64 `json:"hotspot"`
}

// jsonInsight is the actionable-insight DTO emitted under the "insights" key
// of the JSON report. It mirrors hotspot.Insight with the kind rendered as its
// stable machine-readable name.
type jsonInsight struct {
	Kind     string   `json:"kind"`
	Severity string   `json:"severity"`
	Title    string   `json:"title"`
	Detail   string   `json:"detail"`
	Files    []string `json:"files"`
}

func renderJSON(
	w io.Writer,
	results []hotspot.Result,
	couplings []hotspot.CouplingPair,
	summary Summary,
	funcs []hotspot.FunctionResult,
	insights []hotspot.Insight,
) error {
	var rep jsonReport
	rep.SchemaVersion = 1
	if !summary.FirstCommit.IsZero() {
		rep.Summary.FirstCommit = summary.FirstCommit.Format("2006-01-02")
		rep.Summary.LastCommit = summary.LastCommit.Format("2006-01-02")
	}

	rep.Summary.TotalCommits = summary.TotalCommits
	rep.Summary.TotalFiles = summary.TotalFiles
	rep.Summary.HalfLifeDays = summary.HalfLifeDays

	rep.Hotspots = make([]jsonHotspot, 0, len(results))

	maxScore := hotspot.MaxHotspot(results)

	for _, r := range results {
		rep.Hotspots = append(rep.Hotspots, jsonHotspot{
			Path: r.Path, Language: r.Language, Commits: r.Commits,
			Added: r.Added, Deleted: r.Deleted, Churn: r.Churn,
			Weighted: r.Weighted, Authors: r.Authors,
			AuthorNames: r.AuthorNames,
			Cyclomatic:  r.Cyclomatic, SLOC: r.SLOC,
			Indentation: r.Indentation,
			LastTouch:   lastTouch(r.LastTouch),
			Hotspot:     r.Hotspot,
			Risk:        hotspot.RiskBand(r.Hotspot, maxScore),
			TrendFactor: 1,
		})
	}

	for _, p := range couplings {
		rep.Couplings = append(rep.Couplings, jsonCoupling{
			FileA: p.FileA, FileB: p.FileB,
			SharedCommits: p.SharedCommits, Degree: p.Degree,
		})
	}

	if len(funcs) > 0 {
		rep.Functions = make([]jsonFunction, 0, len(funcs))
		for _, fn := range funcs {
			rep.Functions = append(rep.Functions, jsonFunction{
				File:       fn.File,
				Function:   fn.Function,
				Cyclomatic: fn.Cyclomatic,
				LineCount:  fn.LineCount,
				StartLine:  fn.StartLine,
				Hotspot:    fn.Hotspot,
			})
		}
	}

	if len(insights) > 0 {
		rep.Insights = make([]jsonInsight, 0, len(insights))
		for _, in := range insights {
			files := in.Files
			if files == nil {
				files = []string{}
			}

			rep.Insights = append(rep.Insights, jsonInsight{
				Kind:     in.Kind.String(),
				Severity: in.Severity,
				Title:    in.Title,
				Detail:   in.Detail,
				Files:    files,
			})
		}
	}

	enc := jsontext.NewEncoder(w, jsontext.WithIndent("  "))

	return json.MarshalEncode(enc, rep)
}

// fmtAuthors renders author names for display, showing up to 2 names plus a count.
func fmtAuthors(names []string) string {
	switch len(names) {
	case 0:
		return "—"
	case 1, 2:
		return strings.Join(names, ", ")
	default:
		return fmt.Sprintf("%s, %s, +%d", names[0], names[1], len(names)-2)
	}
}

// fmtScoreRel renders a hotspot score on a 0-100 relative scale where the
// highest-scoring file in the result set is 100.0. This matches the relative
// risk bands (critical ≥ 66 of max) so numbers and labels agree. Machine
// formats (CSV, JSON) keep the raw normalized score.
func fmtScoreRel(score, maxScore float64) string {
	if maxScore <= 0 {
		return "0.0"
	}

	return strconv.FormatFloat(score/maxScore*100, 'f', 1, 64)
}

// lastTouch formats a file's last-commit date for display, or "—" if unknown.
func lastTouch(t time.Time) string {
	if t.IsZero() {
		return "—"
	}

	return t.Format("2006-01-02")
}

// truncPath keeps a path within width for terminal display.
func truncPath(p string, width int) string {
	if len(p) <= width {
		return p
	}

	segs := strings.Split(p, "/")
	if len(segs) > 2 {
		return "…" + strings.Join(segs[len(segs)-2:], "/")
	}

	return p
}
