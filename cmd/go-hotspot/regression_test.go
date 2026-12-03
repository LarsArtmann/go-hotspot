package main

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	apierrors "github.com/larsartmann/go-hotspot/internal/errors"
)

func writeRepoFile(t *testing.T, path, content string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}

	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func initRepo(t *testing.T) string {
	t.Helper()

	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}

	dir := t.TempDir()
	execGit(t, "-C", dir, "init")
	execGit(t, "-C", dir, "config", "user.name", "Test")
	execGit(t, "-C", dir, "config", "user.email", "test@example.com")

	return dir
}

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()

	execGit(t, append([]string{"-C", dir}, args...)...)
}

func TestRunFromSubdirectoryAnalyzesWholeRepo(
	t *testing.T,
) { //nolint:paralleltest // uses t.Chdir — mutates process CWD
	repo := initRepo(t)

	writeRepoFile(
		t,
		filepath.Join(repo, "pkg", "a.go"),
		"package pkg\n\nfunc A() int {\n\tif true {\n\t\treturn 1\n\t}\n\n\treturn 0\n}\n",
	)
	writeRepoFile(t, filepath.Join(repo, "pkg", "b.go"), "package pkg\n\nfunc B() {}\n")
	gitIn(t, repo, "add", "-A")

	cmd := exec.CommandContext(t.Context(), "git", "-C", repo, "commit", "-m", "init")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git commit: %v\n%s", err, out)
	}

	t.Chdir(filepath.Join(repo, "pkg"))

	var out, errOut strings.Builder

	if err := run(context.Background(), []string{"--format", "json"}, &out, &errOut, time.Now()); err != nil {
		t.Fatalf("run from subdirectory: %v", err)
	}

	var report struct {
		Hotspots []struct {
			Path string `json:"path"`
		} `json:"hotspots"`
	}

	if err := json.Unmarshal([]byte(out.String()), &report); err != nil {
		t.Fatalf("decode: %v\n%s", err, out.String())
	}

	if len(report.Hotspots) != 2 || report.Hotspots[0].Path != "pkg/a.go" {
		t.Errorf("hotspots = %+v, want pkg/a.go and pkg/b.go", report.Hotspots)
	}

	if strings.Contains(errOut.String(), "no longer exist on disk") {
		t.Errorf("subdirectory run must not blame the repository for missing files: %s", errOut.String())
	}
}

func TestRenameChainKeepsHistoryOnCurrentPath(
	t *testing.T,
) { //nolint:paralleltest // uses t.Chdir — mutates process CWD
	repo := initRepo(t)

	writeRepoFile(t, filepath.Join(repo, "a.go"), "package main\n")
	gitIn(t, repo, "add", "-A")
	gitIn(t, repo, "commit", "-m", "c1", "--date", "2026-01-01T00:00:00Z")
	gitIn(t, repo, "mv", "a.go", "b.go")
	gitIn(t, repo, "commit", "-m", "c2", "--date", "2026-02-01T00:00:00Z")
	gitIn(t, repo, "mv", "b.go", "c.go")
	gitIn(t, repo, "commit", "-m", "c3", "--date", "2026-03-01T00:00:00Z")

	writeRepoFile(t, filepath.Join(repo, "c.go"), "package main\n\nfunc main() {}\n")
	gitIn(t, repo, "add", "-A")
	gitIn(t, repo, "commit", "-m", "c4", "--date", "2026-04-01T00:00:00Z")

	t.Chdir(repo)

	var out, errOut strings.Builder

	if err := run(
		context.Background(),
		[]string{"--format", "json", "--since", "2 years ago"},
		&out,
		&errOut,
		time.Now(),
	); err != nil {
		t.Fatalf("run: %v", err)
	}

	var report struct {
		Hotspots []struct {
			Path    string `json:"path"`
			Commits int    `json:"commits"`
		} `json:"hotspots"`
	}

	if err := json.Unmarshal([]byte(out.String()), &report); err != nil {
		t.Fatalf("decode: %v\n%s", err, out.String())
	}

	if len(report.Hotspots) != 1 || report.Hotspots[0].Path != "c.go" || report.Hotspots[0].Commits != 4 {
		t.Errorf("want only c.go with 4 commits, got %+v", report.Hotspots)
	}

	if strings.Contains(errOut.String(), "no longer exist on disk") {
		t.Errorf("renamed paths must resolve, got: %s", errOut.String())
	}
}

func TestNonASCIIPathIsAnalyzed(t *testing.T) { //nolint:paralleltest // uses t.Chdir — mutates process CWD
	repo := initRepo(t)

	writeRepoFile(t, filepath.Join(repo, "café.go"), "package main\n\nfunc main() {}\n")
	gitIn(t, repo, "add", "-A")
	gitIn(t, repo, "commit", "-m", "init")

	t.Chdir(repo)

	var out, errOut strings.Builder

	if err := run(context.Background(), []string{"--format", "json"}, &out, &errOut, time.Now()); err != nil {
		t.Fatalf("run: %v", err)
	}

	if !strings.Contains(out.String(), `"path": "café.go"`) {
		t.Errorf("café.go missing from report; stderr: %s\n%s", errOut.String(), out.String())
	}
}

func TestListFiltersApplyToScoresAndCoupling(t *testing.T) { //nolint:paralleltest // uses t.Chdir — mutates process CWD
	repo := initRepo(t)

	for i, message := range []string{"one", "two", "three"} {
		writeRepoFile(t, filepath.Join(repo, "hot.go"), "package main\n\nfunc main() {}\n\n// rev "+message+"\n")
		writeRepoFile(t, filepath.Join(repo, "cold.go"), "package main\n\nfunc Cold() {}\n\n// rev "+message+"\n")
		gitIn(t, repo, "add", "-A")
		gitIn(t, repo, "commit", "-m", message, "--date", time.Now().AddDate(0, 0, -(3-i)).Format(time.RFC3339))
	}

	writeRepoFile(t, filepath.Join(repo, "cold.go"), "package main\n")
	gitIn(t, repo, "commit", "-am", "cold only", "--date", time.Now().Format(time.RFC3339))

	t.Chdir(repo)

	var out strings.Builder

	if err := run(
		context.Background(),
		[]string{"--format", "json", "--min-commits", "4"},
		&out,
		io.Discard,
		time.Now(),
	); err != nil {
		t.Fatalf("run: %v", err)
	}

	var report struct {
		Hotspots []struct {
			Path    string  `json:"path"`
			Hotspot float64 `json:"hotspot"`
		} `json:"hotspots"`
		Couplings []struct {
			FileA string `json:"file_a"`
			FileB string `json:"file_b"`
		} `json:"couplings"`
	}

	if err := json.Unmarshal([]byte(out.String()), &report); err != nil {
		t.Fatalf("decode: %v\n%s", err, out.String())
	}

	// cold.go (4 commits) is the only survivor, so it tops both dimensions.
	if len(report.Hotspots) != 1 || report.Hotspots[0].Path != "cold.go" || report.Hotspots[0].Hotspot != 1 {
		t.Errorf("want cold.go alone at hotspot 1.0, got %+v", report.Hotspots)
	}

	for _, pair := range report.Couplings {
		if pair.FileA == "hot.go" || pair.FileB == "hot.go" {
			t.Errorf("coupling lists a file the hotspot table filtered out: %+v", pair)
		}
	}
}

func TestEmptyWindowIsNoCommits(t *testing.T) { //nolint:paralleltest // uses t.Chdir — mutates process CWD
	setupMiniRepo(t)

	var out strings.Builder

	err := run(context.Background(), []string{"--until", "2 days ago"}, &out, io.Discard, time.Now())
	if err == nil {
		t.Fatalf("want an error for an empty window, got report %q", out.String())
	}

	if got := apierrors.ExitCode(err); got != 69 {
		t.Errorf("ExitCode = %d, want 69 (EX_UNAVAILABLE)", got)
	}
}

func TestJSONCarriesRiskBand(t *testing.T) { //nolint:paralleltest // uses t.Chdir via setupMiniRepo
	setupMiniRepo(t)

	var out strings.Builder

	if err := run(context.Background(), []string{"--format", "json"}, &out, io.Discard, time.Now()); err != nil {
		t.Fatalf("run: %v", err)
	}

	var raw map[string]jsontext.Value

	if err := json.Unmarshal([]byte(out.String()), &raw); err != nil {
		t.Fatalf("decode: %v", err)
	}

	if !strings.Contains(string(raw["hotspots"]), `"risk": "critical"`) {
		t.Errorf("want risk field on every hotspot, got %s", raw["hotspots"])
	}
}
