// Package complexity computes source code complexity metrics.
//
// Go files get true cyclomatic complexity via go/ast. Every other language
// gets a keyword-based estimate of McCabe (decision-point keywords counted
// per non-comment line), plus language-neutral indentation metrics.
package complexity

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/larsartmann/go-hotspot/internal/errors"
)

// FileComplexity holds complexity metrics for a single source file.
type FileComplexity struct {
	Path        string
	Language    string
	SLOC        int // non-blank, non-comment source lines
	Indentation int // total indentation units (language-neutral complexity proxy)
	MaxDepth    int // deepest nesting level (indentation units on the most-indented line)
	Cyclomatic  int // Go: true McCabe via go/ast; other languages: keyword-based McCabe estimate
	Functions   []FuncComplexity
}

// FuncComplexity holds per-function metrics (Go only).
type FuncComplexity struct {
	Name       string
	Cyclomatic int
	StartLine  int
	LineCount  int
}

// tabWidth is the number of space-equivalents for one tab character.
const tabWidth = 4

// Analyze computes complexity metrics for a file.
// Returns an error if the file cannot be read or parsed; the returned
// FileComplexity is zero-value in that case.
func Analyze(path string) (FileComplexity, error) {
	fc := FileComplexity{Path: path, Language: detectLanguage(path)}

	data, err := os.ReadFile(path)
	if err != nil {
		return fc, errors.AnalysisRead(path, err)
	}

	lines := strings.Split(string(data), "\n")

	switch fc.Language {
	case "Go":
		fc.SLOC, fc.Indentation, fc.MaxDepth = countLines(lines, fc.Language)

		cyc, funcs, parseErr := analyzeGo(path, data)
		if parseErr != nil {
			return fc, errors.AnalysisParse(path, parseErr)
		}

		fc.Cyclomatic = cyc
		fc.Functions = funcs
	case "Templ":
		// Markup nesting is presentation, not branching: indentation metrics
		// count only Go-logic lines and cyclomatic is keyword-estimated (see
		// templ.go — the generic indentation estimate inflated .templ CYC
		// ~7.6x vs keyword scoring on the 2026-10-09 fleet measurement).
		fc.SLOC, fc.Indentation, fc.MaxDepth, fc.Cyclomatic = analyzeTempl(lines)
	default:
		fc.SLOC, fc.Indentation, fc.MaxDepth = countLines(lines, fc.Language)

		// Non-Go cyclomatic is a keyword-based estimate of McCabe: one point
		// per branching keyword or short-circuit operator on non-comment lines.
		fc.Cyclomatic = estimateCyclomatic(lines, fc.Language)
	}

	return fc, nil
}

// countLines returns SLOC, total indentation, and max nesting depth for lang.
func countLines(lines []string, lang string) (int, int, int) {
	var sloc, totalIndent, maxDepth int
	blockDepth := 0

	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}

		inBlock := usesBlockComments(lang) && blockDepth > 0
		if usesBlockComments(lang) {
			blockDepth = nextBlockDepth(blockDepth, trimmed)
		}

		if inBlock || isCommentLine(trimmed, lang) {
			continue
		}

		if isBraceOnly(trimmed) {
			continue
		}

		sloc++
		indent := leadingIndent(raw)
		totalIndent += indent

		depth := indent / tabWidth
		if depth > maxDepth {
			maxDepth = depth
		}
	}

	return sloc, totalIndent, maxDepth
}

// leadingIndent returns the space-equivalent count of leading whitespace.
func leadingIndent(line string) int {
	n := 0

	for _, ch := range line {
		switch ch {
		case '\t':
			n += tabWidth
		case ' ':
			n++
		default:
			return n
		}
	}

	return n
}

// lineCommentPrefix maps a language to its line-comment prefix; languages
// missing from the table use //.
var lineCommentPrefix = map[string]string{
	"Go": "//", "Templ": "//", "JavaScript": "//", "JSX": "//",
	"TypeScript": "//", "TSX": "//", "Rust": "//", "Java": "//",
	"C": "//", "C++": "//", "C#": "//", "Swift": "//", "Kotlin": "//",
	"Dart": "//", "Svelte": "//", "Vue": "//", "Astro": "//", "Other": "//",
	"Python": "#", "Bash": "#", "Ruby": "#", "Elixir": "#", "Zig": "#",
	"Lua": "--", "Haskell": "--", "Erlang": "%", "Clojure": ";",
}

// decisionPointRe maps a language to its decision-point regex for the McCabe
// estimate; PHP and unknown languages use the C-family default.
var decisionPointRe = map[string]*regexp.Regexp{
	"Swift":  regexp.MustCompile(`\b(if|for|while|case|catch|elif|elsif|when)\b|&&|\|\|`),
	"Kotlin": regexp.MustCompile(`\b(if|for|while|case|catch|elif|elsif|when)\b|&&|\|\|`),
	"Rust":   regexp.MustCompile(`\b(if|while|match)\b|&&|\|\||=>`),
	"Python": regexp.MustCompile(`\b(if|elif|for|while|except|and|or)\b`),
	"Ruby":   regexp.MustCompile(`\b(if|elsif|unless|while|until|for|when|rescue)\b|&&|\|\|`),
	"Bash":   regexp.MustCompile(`\b(if|elif|while|until|for|case)\b|&&|\|\|`),
	"Lua":    regexp.MustCompile(`\b(if|elseif|while|for|and|or)\b`),

	"default": regexp.MustCompile(`\b(if|for|while|case|catch|elif|elsif)\b|&&|\|\|`),
}

// estimateCyclomatic returns 1 plus lang's decision-point keyword matches on
// non-comment lines.
func estimateCyclomatic(lines []string, lang string) int {
	re := decisionPointRe[lang]
	if re == nil {
		re = decisionPointRe["default"]
	}

	points := 1
	blockDepth := 0

	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}

		inBlock := usesBlockComments(lang) && blockDepth > 0
		if usesBlockComments(lang) {
			blockDepth = nextBlockDepth(blockDepth, trimmed)
		}

		if inBlock || isCommentLine(trimmed, lang) {
			continue
		}

		points += len(re.FindAllString(trimmed, -1))
	}

	return points
}

// usesBlockComments reports whether lang has /* */ block comments (the
// slash-comment family).
func usesBlockComments(lang string) bool {
	return lineCommentPrefix[lang] == "//"
}

// nextBlockDepth advances the /* */ block depth by one line's markers.
func nextBlockDepth(depth int, trimmed string) int {
	depth += strings.Count(trimmed, "/*") - strings.Count(trimmed, "*/")
	if depth < 0 {
		return 0
	}

	return depth
}

// isCommentLine reports whether a trimmed line is comment-only in lang.
// Lines inside an open /* */ block are handled by the caller, which tracks
// block state across lines.
func isCommentLine(t string, lang string) bool {
	if strings.HasPrefix(t, "#!") {
		return false
	}

	if usesBlockComments(lang) &&
		(strings.HasPrefix(t, "/*") || strings.HasPrefix(t, "*/")) {
		return true
	}

	prefix, ok := lineCommentPrefix[lang]
	if !ok {
		prefix = "//"
	}

	return strings.HasPrefix(t, prefix)
}

// isBraceOnly reports whether a trimmed line is only structural punctuation
// (braces, semicolons, parentheses) with no executable content.
func isBraceOnly(t string) bool {
	for _, ch := range t {
		switch ch {
		case '{', '}', '(', ')', ';', ',':
			continue
		default:
			return false
		}
	}

	return t != ""
}

// analyzeGo parses Go source and returns cyclomatic complexity + function breakdown.
func analyzeGo(path string, src []byte) (int, []FuncComplexity, error) {
	fset := token.NewFileSet()

	f, err := parser.ParseFile(fset, path, src, parser.ParseComments)
	if err != nil {
		return 1, nil, err
	}

	var funcs []FuncComplexity

	total := 1

	ast.Inspect(f, func(n ast.Node) bool {
		fn, ok := n.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			return true
		}

		cyc := cyclomaticOfFunc(fn)
		total += cyc - 1 // function starts at 1, so subtract the base
		funcs = append(funcs, FuncComplexity{
			Name:       funcName(fn),
			Cyclomatic: cyc,
			StartLine:  fset.Position(fn.Body.Pos()).Line,
			LineCount:  fset.Position(fn.Body.End()).Line - fset.Position(fn.Body.Pos()).Line,
		})

		return true
	})

	if total < 1 {
		total = 1
	}

	return total, funcs, nil
}

// cyclomaticOfFunc computes McCabe cyclomatic complexity for a Go function.
// Base = 1, +1 for each decision point.
func cyclomaticOfFunc(fn *ast.FuncDecl) int {
	if fn.Body == nil {
		return 1
	}

	cyc := 1

	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt,
			*ast.TypeSwitchStmt, *ast.SelectStmt:
			cyc++
		case *ast.CaseClause:
			// default case doesn't add complexity, only case with values
			if len(n.List) > 0 {
				cyc++
			}
		case *ast.CommClause:
			if n.Comm != nil {
				cyc++
			}
		case *ast.BinaryExpr:
			if n.Op == token.LAND || n.Op == token.LOR {
				cyc++
			}
		}

		return true
	})

	return cyc
}

// funcName returns a readable name for a function declaration.
func funcName(fn *ast.FuncDecl) string {
	if fn.Recv != nil && len(fn.Recv.List) > 0 {
		// Method: ReceiverType.MethodName
		recv := typeString(fn.Recv.List[0].Type)

		return recv + "." + fn.Name.Name
	}

	return fn.Name.Name
}

// typeString returns a rough string representation of a type expression.
func typeString(expr ast.Expr) string {
	switch t := expr.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.StarExpr:
		return "*" + typeString(t.X)
	case *ast.IndexExpr:
		return typeString(t.X)
	default:
		return "T"
	}
}

// languageByExt maps file extensions to display language names. A table beats
// a switch here: adding a language is a data change, not a complexity change.
var languageByExt = map[string]string{
	".go": "Go", ".py": "Python",
	".js": "JavaScript", ".mjs": "JavaScript", ".cjs": "JavaScript",
	".jsx": "JSX", ".ts": "TypeScript", ".tsx": "TSX", ".mts": "TypeScript", ".cts": "TypeScript",
	".rs": "Rust", ".java": "Java",
	".c": "C", ".h": "C",
	".cpp": "C++", ".cc": "C++", ".cxx": "C++", ".hpp": "C++",
	".cs": "C#", ".rb": "Ruby", ".php": "PHP",
	".sh": "Bash", ".bash": "Bash",
	".scala": "Scala", ".sc": "Scala", ".swift": "Swift", ".kt": "Kotlin", ".kts": "Kotlin",
	".lua": "Lua", ".templ": "Templ", ".svelte": "Svelte", ".vue": "Vue", ".astro": "Astro",
	".ex": "Elixir", ".exs": "Elixir", ".erl": "Erlang", ".hrl": "Erlang",
	".hs": "Haskell", ".dart": "Dart", ".zig": "Zig",
	".clj": "Clojure", ".cljs": "Clojure", ".edn": "Clojure",
}

// detectLanguage returns the language name based on file extension.
func detectLanguage(path string) string {
	if lang, ok := languageByExt[filepath.Ext(path)]; ok {
		return lang
	}

	return "Other"
}
