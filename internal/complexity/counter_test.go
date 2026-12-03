package complexity

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, name, content string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	return path
}

func TestCountLines(t *testing.T) {
	source := `package main

// This is a comment
func main() {
	if true {
		fmt.Println("a")
	}
}
`
	sloc, indent, maxDepth := countLines(strings.Split(source, "\n"), "Go")
	// Non-blank, non-comment, non-brace-only lines: package, func, if, Println
	if sloc != 4 {
		t.Errorf("SLOC = %d, want 4", sloc)
	}

	if indent == 0 {
		t.Error("indentation should be > 0 for indented code")
	}

	if maxDepth < 2 {
		t.Errorf("maxDepth = %d, want >= 2", maxDepth)
	}
}

func TestCountLinesBlanksAndComments(t *testing.T) {
	source := "\n\n   \n// comment\n  /* block */\n/* open block\n  * continuation\nstill open */\n"

	sloc, _, _ := countLines(strings.Split(source, "\n"), "Go")
	if sloc != 0 {
		t.Errorf("SLOC = %d, want 0 (all blank/comment)", sloc)
	}
}

func TestCountLinesLanguageAwareComments(t *testing.T) {
	cases := []struct {
		name string
		lang string
		line string
		want int
	}{
		{"pointer dereference is code in Go", "Go", "*p = x", 1},
		{"preprocessor directive is code in C", "C", "#include <stdio.h>", 1},
		{"hash is a comment in Python", "Python", "# comment", 0},
		{"hash is a comment in Bash", "Bash", "# comment", 0},
		{"line comment in JavaScript", "JavaScript", "// note", 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sloc, _, _ := countLines([]string{tc.line}, tc.lang)
			if sloc != tc.want {
				t.Errorf("countLines(%q, %q) SLOC = %d, want %d", tc.line, tc.lang, sloc, tc.want)
			}
		})
	}
}

func TestCountLinesJavaScriptBlockComment(t *testing.T) {
	source := `let a = 1;
/* header
 * bullet one
 * bullet two
 */
let b = 2;
`
	sloc, _, _ := countLines(strings.Split(source, "\n"), "JavaScript")
	if sloc != 2 {
		t.Errorf("SLOC = %d, want 2 (multi-line block comment fully excluded)", sloc)
	}
}

func TestLeadingIndent(t *testing.T) {
	cases := map[string]int{
		"no indent":      0,
		"\ttab":          tabWidth,
		"\t\tdouble tab": tabWidth * 2,
		"    four space": 4,
		"  two space":    2,
	}
	for line, want := range cases {
		if got := leadingIndent(line); got != want {
			t.Errorf("leadingIndent(%q) = %d, want %d", line, got, want)
		}
	}
}

func TestIsCommentLine(t *testing.T) {
	cases := []struct {
		line string
		lang string
		want bool
	}{
		{"// line comment", "Go", true},
		{"/* block start", "Go", true},
		{"*/ block end", "Go", true},
		{"* continuation outside a block", "Go", false},
		{"-- lua comment", "Lua", true},
		{"-- haskell comment", "Haskell", true},
		{"; clojure comment", "Clojure", true},
		{"% erlang comment", "Erlang", true},
		{"#!/bin/bash", "Bash", false},
		{"# python comment", "Python", true},
		{"# bash comment", "Bash", true},
		{"#include <stdio.h>", "C", false},
		{"normal code", "Go", false},
		{"", "Go", false},
	}
	for _, tc := range cases {
		if got := isCommentLine(tc.line, tc.lang); got != tc.want {
			t.Errorf("isCommentLine(%q, %q) = %v, want %v", tc.line, tc.lang, got, tc.want)
		}
	}
}

func TestAnalyzeGoCyclomatic(t *testing.T) {
	source := `package main

import "fmt"

func simple() {
	fmt.Println("hello")
}

func complex(x int) int {
	if x > 0 {
		for i := 0; i < x; i++ {
			if i%2 == 0 && i > 1 {
				fmt.Println(i)
			}
		}
	}
	switch x {
	case 1:
		return 1
	case 2:
		return 2
	default:
		return 0
	}
}

type Foo struct{}

func (f Foo) method() bool {
	return true
}
`
	path := writeFile(t, "test.go", source)

	fc, err := Analyze(path)
	if err != nil {
		t.Fatalf("Analyze failed: %v", err)
	}

	if fc.Language != "Go" {
		t.Errorf("Language = %q, want Go", fc.Language)
	}
	// complex(): if(+1) for(+1) if(+1) &&(+1) switch(+1) case1(+1) case2(+1) = 7 decisions + 1 base = 8
	// simple(): 1, method(): 1
	// Total = 1 + (8-1) + (1-1) + (1-1) = 8
	if fc.Cyclomatic != 8 {
		t.Errorf("Cyclomatic = %d, want 8", fc.Cyclomatic)
	}

	if len(fc.Functions) != 3 {
		t.Errorf("Functions = %d, want 3", len(fc.Functions))
	}

	names := make(map[string]bool)
	for _, fn := range fc.Functions {
		names[fn.Name] = true
	}

	if !names["simple"] {
		t.Error("missing function 'simple'")
	}

	if !names["complex"] {
		t.Error("missing function 'complex'")
	}

	if !names["Foo.method"] {
		t.Error("missing method 'Foo.method'")
	}

	var complexFn FuncComplexity

	for _, fn := range fc.Functions {
		if fn.Name == "complex" {
			complexFn = fn
		}
	}

	if complexFn.Cyclomatic != 8 {
		t.Errorf("complex() cyclomatic = %d, want 8", complexFn.Cyclomatic)
	}
}

func TestAnalyzeGoBodylessFuncDecl(t *testing.T) {
	source := `package main

// Syscall is implemented in assembly.
func Syscall(trap, a1, a2, a3 uintptr) (r1, r2 uintptr, err int)
`
	path := writeFile(t, "asm.go", source)

	fc, err := Analyze(path)
	if err != nil {
		t.Fatalf("Analyze failed: %v", err)
	}

	if len(fc.Functions) != 0 {
		t.Errorf("Functions = %d, want 0 (bodyless declaration must be skipped)", len(fc.Functions))
	}

	if fc.Cyclomatic != 1 {
		t.Errorf("Cyclomatic = %d, want 1", fc.Cyclomatic)
	}
}

func TestAnalyzeGoSelectStmt(t *testing.T) {
	source := `package main

func selectFunc(ch chan int) int {
	select {
	case v := <-ch:
		if v > 0 || v < -100 {
			return v
		}
		return 0
	default:
		return -1
	}
}
`
	path := writeFile(t, "select.go", source)

	fc, err := Analyze(path)
	if err != nil {
		t.Fatalf("Analyze failed: %v", err)
	}
	// select(+1) comm case(+1) if(+1) ||(+1) = 4 decisions + 1 base = 5
	if fc.Cyclomatic != 5 {
		t.Errorf("Cyclomatic = %d, want 5", fc.Cyclomatic)
	}
}

func TestAnalyzeGoSelectCommCases(t *testing.T) {
	cases := []struct {
		name   string
		source string
		want   int
	}{
		{
			name: "comm case counts, default does not",
			source: `package main

func pick(ch chan int) int {
	select {
	case <-ch:
		return 1
	default:
		return 0
	}
}
`,
			want: 3,
		},
		{
			name: "default-only select counts the select once",
			source: `package main

func fallback(ch chan int) int {
	select {
	default:
		return 0
	}
}
`,
			want: 2,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fc, err := Analyze(writeFile(t, "select.go", tc.source))
			if err != nil {
				t.Fatalf("Analyze: %v", err)
			}

			if fc.Cyclomatic != tc.want {
				t.Errorf("Cyclomatic = %d, want %d", fc.Cyclomatic, tc.want)
			}
		})
	}
}

func TestAnalyzeNonGoCyclomaticEstimate(t *testing.T) {
	tsSource := `function pick(a: number, b: number): number {
	let total = 0;
	if (a > 0) {
		total = 1;
	}
	if (b > 0 && a > 2) {
		total = 2;
	}
	for (let i = 0; i < b; i++) {
		if (total > 0 && i > 1) {
			total += i;
		}
	}
	return total;
}
`
	goSource := `package main

func pick(a, b int) int {
	total := 0
	if a > 0 {
		total = 1
	}
	if b > 0 && a > 2 {
		total = 2
	}
	for i := 0; i < b; i++ {
		if total > 0 && i > 1 {
			total += i
		}
	}
	return total
}
`
	tsFC, err := Analyze(writeFile(t, "pick.ts", tsSource))
	if err != nil {
		t.Fatalf("Analyze ts failed: %v", err)
	}

	goFC, err := Analyze(writeFile(t, "pick.go", goSource))
	if err != nil {
		t.Fatalf("Analyze go failed: %v", err)
	}

	// 3 ifs + 1 for + 2 && = 6 decision points + 1 base = 7 in both languages.
	if tsFC.Cyclomatic != 7 {
		t.Errorf("TypeScript Cyclomatic = %d, want 7", tsFC.Cyclomatic)
	}

	if goFC.Cyclomatic != 7 {
		t.Errorf("Go Cyclomatic = %d, want 7", goFC.Cyclomatic)
	}
}

func TestAnalyzePythonCyclomatic(t *testing.T) {
	source := `def handle(x):
    # if x is huge and negative we bail
    if x > 0:
        return 1
    elif x < 0:
        return 2
    try:
        return int(x)
    except ValueError:
        return 0
`
	path := writeFile(t, "handle.py", source)

	fc, err := Analyze(path)
	if err != nil {
		t.Fatalf("Analyze failed: %v", err)
	}

	// Base 1 + if + elif + except = 4; the comment's if/and must not count.
	if fc.Cyclomatic != 4 {
		t.Errorf("Cyclomatic = %d, want 4 (base 1 + if + elif + except)", fc.Cyclomatic)
	}
}

func TestAnalyzeNonGo(t *testing.T) {
	source := `def hello():
    if True:
        print("a")
    else:
        print("b")
`
	path := writeFile(t, "test.py", source)

	fc, err := Analyze(path)
	if err != nil {
		t.Fatalf("Analyze failed: %v", err)
	}

	if fc.Language != "Python" {
		t.Errorf("Language = %q, want Python", fc.Language)
	}

	if fc.SLOC == 0 {
		t.Error("SLOC should be > 0")
	}

	if fc.Indentation == 0 {
		t.Error("Indentation should be > 0")
	}

	if len(fc.Functions) != 0 {
		t.Error("Non-Go should have no function breakdown")
	}

	if fc.Cyclomatic < 1 {
		t.Error("Cyclomatic should be >= 1")
	}
}

func TestAnalyzeMissingFile(t *testing.T) {
	t.Parallel()

	fc, err := Analyze("/nonexistent/file.go")
	if err == nil {
		t.Error("expected error for missing file")
	}

	if fc.SLOC != 0 || fc.Cyclomatic != 0 {
		t.Error("missing file should return zero-value complexity")
	}
}

func TestDetectLanguage(t *testing.T) {
	cases := map[string]string{
		"main.go":     "Go",
		"app.py":      "Python",
		"index.js":    "JavaScript",
		"App.tsx":     "TSX",
		"main.rs":     "Rust",
		"Main.java":   "Java",
		"main.c":      "C",
		"main.cpp":    "C++",
		"Program.cs":  "C#",
		"app.rb":      "Ruby",
		"index.php":   "PHP",
		"run.sh":      "Bash",
		"build.scala": "Scala",
		"main.swift":  "Swift",
		"Main.kt":     "Kotlin",
		"config.lua":  "Lua",
		"README.md":   "Other",
		"unknown.xyz": "Other",
	}
	for path, want := range cases {
		if got := detectLanguage(path); got != want {
			t.Errorf("detectLanguage(%q) = %q, want %q", path, got, want)
		}
	}
}

func BenchmarkAnalyze(b *testing.B) {
	source := `package main

import "fmt"

func alpha(x int) int {
	if x > 0 {
		for i := 0; i < x; i++ {
			if i%2 == 0 && i > 1 {
				fmt.Println(i)
			}
		}
	}
	switch x {
	case 1:
		return 1
	case 2:
		return 2
	default:
		return 0
	}
}

func beta(s string) bool {
	for _, c := range s {
		if c == 'x' || c == 'y' {
			return true
		}
	}
	return false
}
`

	path := filepath.Join(b.TempDir(), "bench.go")
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()

	for range b.N {
		Analyze(path)
	}
}
