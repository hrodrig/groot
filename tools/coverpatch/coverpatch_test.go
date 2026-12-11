package coverpatch

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseUnifiedDiff_addedLines(t *testing.T) {
	diff := `diff --git a/internal/foo/bar.go b/internal/foo/bar.go
--- a/internal/foo/bar.go
+++ b/internal/foo/bar.go
@@ -10,0 +11,2 @@
+func Hello() {
+	return
}
diff --git a/internal/foo/bar_test.go b/internal/foo/bar_test.go
--- a/internal/foo/bar_test.go
+++ b/internal/foo/bar_test.go
@@ -1,0 +2 @@
+func TestHello(t *testing.T) {}
diff --git a/README.md b/README.md
--- a/README.md
+++ b/README.md
@@ -1,0 +2 @@
+note
`
	got, err := ParseUnifiedDiff(diff)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := got["internal/foo/bar_test.go"]; ok {
		t.Fatal("test files must be skipped")
	}
	if _, ok := got["README.md"]; ok {
		t.Fatal("non-go files must be skipped")
	}
	lines := got["internal/foo/bar.go"]
	if len(lines) != 2 {
		t.Fatalf("want 2 lines, got %v", lines)
	}
	if _, ok := lines[11]; !ok {
		t.Fatalf("missing line 11: %v", lines)
	}
	if _, ok := lines[12]; !ok {
		t.Fatalf("missing line 12: %v", lines)
	}
}

func TestParseUnifiedDiff_skipsTools(t *testing.T) {
	diff := `diff --git a/tools/coverpatch/coverpatch.go b/tools/coverpatch/coverpatch.go
--- a/tools/coverpatch/coverpatch.go
+++ b/tools/coverpatch/coverpatch.go
@@ -1,0 +2 @@
+func Helper() {}
`
	got, err := ParseUnifiedDiff(diff)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := got["tools/coverpatch/coverpatch.go"]; ok {
		t.Fatal("tools/ must be skipped from product patch coverage")
	}
}

func TestEvaluate_patchPct(t *testing.T) {
	profile := map[string][]Block{
		"internal/foo/bar.go": {
			{StartLine: 11, EndLine: 12, NumStmt: 2, Count: 1},
			{StartLine: 20, EndLine: 20, NumStmt: 1, Count: 0},
		},
	}
	changed := map[string]map[int]struct{}{
		"internal/foo/bar.go": {11: {}, 12: {}, 20: {}, 99: {}},
	}
	res := Evaluate(profile, changed)
	// lines 11–12 covered, 20 uncovered; 99 not in profile → not coverable
	if res.Coverable != 3 || res.Covered != 2 {
		t.Fatalf("got %+v", res)
	}
	if pct := res.Pct(); pct < 66.6 || pct > 66.7 {
		t.Fatalf("pct=%v", pct)
	}
}

func TestEvaluate_oneLineInLargeUncoveredBlock(t *testing.T) {
	// Changing one line inside a large untested function must cost 1, not NumStmt.
	profile := map[string][]Block{
		"internal/cli/cli.go": {
			{StartLine: 100, EndLine: 200, NumStmt: 53, Count: 0},
		},
	}
	changed := map[string]map[int]struct{}{
		"internal/cli/cli.go": {157: {}},
	}
	res := Evaluate(profile, changed)
	if res.Coverable != 1 || res.Covered != 0 {
		t.Fatalf("got %+v", res)
	}
}

func TestParseProfile_stripsModule(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "c.out")
	content := "mode: atomic\n" +
		"github.com/hrodrig/groot/internal/foo/bar.go:11.1,12.2 2 1\n" +
		"github.com/hrodrig/groot/internal/foo/bar.go:20.1,20.2 1 0\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := ParseProfile(path, "github.com/hrodrig/groot")
	if err != nil {
		t.Fatal(err)
	}
	blocks := got["internal/foo/bar.go"]
	if len(blocks) != 2 {
		t.Fatalf("got %#v", got)
	}
	if blocks[0].Count != 1 || blocks[0].NumStmt != 2 || blocks[1].Count != 0 {
		t.Fatalf("counts: %#v", blocks)
	}
}

func TestResultPct_empty(t *testing.T) {
	if (Result{}).Pct() != 100 {
		t.Fatal("empty patch should be 100%")
	}
}

func TestRun_missingBase(t *testing.T) {
	if code := Run(nil, io.Discard, io.Discard); code != 2 {
		t.Fatalf("want exit 2, got %d", code)
	}
}

func TestRun_missingProfile(t *testing.T) {
	root := t.TempDir()
	mustRun(t, root, "git", "init")
	mustRun(t, root, "git", "config", "user.email", "test@example.com")
	mustRun(t, root, "git", "config", "user.name", "test")
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/app\n\ngo 1.22\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustRun(t, root, "git", "add", ".")
	mustRun(t, root, "git", "commit", "-m", "base")
	base := strings.TrimSpace(mustOutput(t, root, "git", "rev-parse", "HEAD"))
	code := Run([]string{"-C", root, "-profile", filepath.Join(root, "missing.out"), "-base", base}, io.Discard, io.Discard)
	if code != 2 {
		t.Fatalf("want exit 2, got %d", code)
	}
}

func TestModulePath(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := ModulePath(root)
	if err != nil || got != "example.com/x" {
		t.Fatalf("got %q %v", got, err)
	}
	if _, err := ModulePath(t.TempDir()); err == nil {
		t.Fatal("expected error for missing go.mod")
	}
	empty := t.TempDir()
	if err := os.WriteFile(filepath.Join(empty, "go.mod"), []byte("go 1.22\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ModulePath(empty); err == nil {
		t.Fatal("expected error when module line missing")
	}
}

func TestParseProfile_badLine(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad.out")
	if err := os.WriteFile(path, []byte("mode: set\nnot-a-valid-line\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseProfile(path, "m"); err == nil {
		t.Fatal("expected parse error")
	}
}

func TestRun_passesOnCoveredPatch(t *testing.T) {
	root := t.TempDir()
	mustRun(t, root, "git", "init")
	mustRun(t, root, "git", "config", "user.email", "test@example.com")
	mustRun(t, root, "git", "config", "user.name", "test")
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/app\n\ngo 1.22\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	pkg := filepath.Join(root, "pkg")
	if err := os.MkdirAll(pkg, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkg, "a.go"), []byte("package pkg\n\nfunc A() int { return 1 }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustRun(t, root, "git", "add", ".")
	mustRun(t, root, "git", "commit", "-m", "base")
	base := strings.TrimSpace(mustOutput(t, root, "git", "rev-parse", "HEAD"))

	if err := os.WriteFile(filepath.Join(pkg, "a.go"), []byte("package pkg\n\nfunc A() int {\n\treturn 2\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustRun(t, root, "git", "add", ".")
	mustRun(t, root, "git", "commit", "-m", "change")

	profile := filepath.Join(root, "coverage.out")
	// Lines 3–4 are the changed body of A(); mark them covered.
	content := "mode: set\nexample.com/app/pkg/a.go:3.16,5.2 2 1\n"
	if err := os.WriteFile(profile, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	code := Run([]string{"-C", root, "-profile", profile, "-base", base, "-min", "80"}, io.Discard, io.Discard)
	if code != 0 {
		t.Fatalf("want exit 0, got %d", code)
	}
}

func TestRun_failsBelowMin(t *testing.T) {
	root := t.TempDir()
	mustRun(t, root, "git", "init")
	mustRun(t, root, "git", "config", "user.email", "test@example.com")
	mustRun(t, root, "git", "config", "user.name", "test")
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/app\n\ngo 1.22\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	pkg := filepath.Join(root, "pkg")
	if err := os.MkdirAll(pkg, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkg, "a.go"), []byte("package pkg\n\nfunc A() int { return 1 }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustRun(t, root, "git", "add", ".")
	mustRun(t, root, "git", "commit", "-m", "base")
	base := strings.TrimSpace(mustOutput(t, root, "git", "rev-parse", "HEAD"))

	if err := os.WriteFile(filepath.Join(pkg, "a.go"), []byte("package pkg\n\nfunc A() int {\n\treturn 2\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustRun(t, root, "git", "add", ".")
	mustRun(t, root, "git", "commit", "-m", "change")

	profile := filepath.Join(root, "coverage.out")
	content := "mode: set\nexample.com/app/pkg/a.go:3.16,5.2 2 0\n"
	if err := os.WriteFile(profile, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	code := Run([]string{"-C", root, "-profile", profile, "-base", base, "-min", "80"}, io.Discard, io.Discard)
	if code != 1 {
		t.Fatalf("want exit 1, got %d", code)
	}
}

func TestParseProfileLineErrors(t *testing.T) {
	cases := []string{
		"mode-only",
		"file.go:1.1,2.2 notint 1",
		"file.go:1.1,2.2 1 notint",
		"file.go 1 1",
		"file.go:1.1 1 1",
		"file.go:x.1,2.2 1 1",
		"file.go:1.1,y.2 1 1",
	}
	for _, line := range cases {
		if _, _, _, _, _, err := parseProfileLine(line); err == nil {
			t.Fatalf("expected error for %q", line)
		}
	}
}

func TestParseProfileScannerError(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "long.out")
	if err := os.WriteFile(path, []byte("mode: set\n"+strings.Repeat("a", 70*1024)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseProfile(path, "m"); err == nil {
		t.Fatal("expected scanner error for an oversized profile line")
	}
}

func TestChangedLinesGitError(t *testing.T) {
	root := t.TempDir()
	mustRun(t, root, "git", "init")
	mustRun(t, root, "git", "config", "user.email", "test@example.com")
	mustRun(t, root, "git", "config", "user.name", "test")
	if err := os.WriteFile(filepath.Join(root, "README"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustRun(t, root, "git", "add", ".")
	mustRun(t, root, "git", "commit", "-m", "base")
	if _, err := ChangedLines(root, "missing-base"); err == nil {
		t.Fatal("expected git diff error for a missing base")
	}
	if _, err := ChangedLines(filepath.Join(root, "missing"), "HEAD"); err == nil {
		t.Fatal("expected git error for a missing repository path")
	}
	t.Setenv("PATH", "")
	if _, err := ChangedLines(root, "HEAD"); err == nil {
		t.Fatal("expected git lookup error when PATH is empty")
	}
}

func TestParseUnifiedDiffHelpers(t *testing.T) {
	if _, err := hunkNewStart("@@ "); err != nil {
		t.Fatal(err)
	}
	if n, err := hunkNewStart("@@ -1 +"); err != nil || n != 0 {
		t.Fatalf("empty hunk start: %d %v", n, err)
	}
	if _, err := hunkNewStart("@@ -1 +nope"); err == nil {
		t.Fatal("expected hunk parse error")
	}
	if n, err := hunkNewStart("@@ -1 +4,2 @@"); err != nil || n != 4 {
		t.Fatalf("hunk start: %d %v", n, err)
	}

	changed := map[string]map[int]struct{}{}
	if next := applyDiffBodyLine(changed, "a.go", " context", 7); next != 8 {
		t.Fatalf("context line next=%d", next)
	}
	if next := applyDiffBodyLine(changed, "a.go", `\ No newline at end of file`, 8); next != 8 {
		t.Fatalf("marker line next=%d", next)
	}

	diff := "diff --git a/internal/foo/bar.go b/internal/foo/bar.go\n" +
		"--- a/internal/foo/bar.go\n" +
		"+++ b/internal/foo/bar.go\n" +
		"@@ -1 +bad\n" +
		"+added\n"
	if _, err := ParseUnifiedDiff(diff); err == nil {
		t.Fatal("expected hunk error from unified diff")
	}

	contextDiff := "diff --git a/internal/foo/bar.go b/internal/foo/bar.go\n" +
		"--- a/internal/foo/bar.go\n" +
		"+++ b/internal/foo/bar.go\n" +
		"@@ -1,2 +1,3 @@\n" +
		" keep\n" +
		"+added\n" +
		"\\ No newline at end of file\n"
	got, err := ParseUnifiedDiff(contextDiff)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := got["internal/foo/bar.go"][2]; !ok {
		t.Fatalf("added line after context: %v", got)
	}

	docDiff := "diff --git a/internal/foo/doc.go b/internal/foo/doc.go\n" +
		"--- a/internal/foo/doc.go\n" +
		"+++ b/internal/foo/doc.go\n" +
		"@@ -1,0 +2 @@\n" +
		"+package foo\n"
	got, err = ParseUnifiedDiff(docDiff)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := got["internal/foo/doc.go"]; ok {
		t.Fatal("doc.go must be skipped")
	}
}

func TestEvaluateSkipsMissingProfile(t *testing.T) {
	res := Evaluate(map[string][]Block{}, map[string]map[int]struct{}{
		"internal/foo/bar.go":   {1: {}},
		"internal/foo/empty.go": {},
	})
	if res.Coverable != 0 || res.Covered != 0 {
		t.Fatalf("got %+v", res)
	}
	profile := map[string][]Block{
		"internal/foo/empty.go": {{StartLine: 1, EndLine: 1, NumStmt: 1, Count: 1}},
	}
	res = Evaluate(profile, map[string]map[int]struct{}{
		"internal/foo/empty.go": {},
	})
	if res.Coverable != 0 {
		t.Fatalf("empty change set: %+v", res)
	}
}

func TestRunAbsPathError(t *testing.T) {
	orig := absPath
	absPath = func(string) (string, error) { return "", os.ErrInvalid }
	t.Cleanup(func() { absPath = orig })
	if code := Run([]string{"-base", "HEAD"}, io.Discard, io.Discard); code != 2 {
		t.Fatalf("abs error: %d", code)
	}
}

func TestRunFlagAndRepoErrors(t *testing.T) {
	if code := Run([]string{"-nope"}, io.Discard, io.Discard); code != 2 {
		t.Fatalf("bad flag: %d", code)
	}
	root := t.TempDir()
	if code := Run([]string{"-C", root, "-base", "HEAD"}, io.Discard, io.Discard); code != 2 {
		t.Fatalf("missing go.mod: %d", code)
	}

	mustRun(t, root, "git", "init")
	mustRun(t, root, "git", "config", "user.email", "test@example.com")
	mustRun(t, root, "git", "config", "user.name", "test")
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/app\n\ngo 1.22\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustRun(t, root, "git", "add", ".")
	mustRun(t, root, "git", "commit", "-m", "base")
	base := strings.TrimSpace(mustOutput(t, root, "git", "rev-parse", "HEAD"))
	profile := filepath.Join(root, "coverage.out")
	if err := os.WriteFile(profile, []byte("mode: set\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := Run([]string{"-C", root, "-profile", profile, "-base", "missing-base"}, io.Discard, io.Discard); code != 2 {
		t.Fatalf("bad base: %d", code)
	}

	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustRun(t, root, "git", "add", ".")
	mustRun(t, root, "git", "commit", "-m", "docs")
	if code := Run([]string{"-C", root, "-profile", profile, "-base", base, "-min", "80"}, io.Discard, io.Discard); code != 0 {
		t.Fatalf("empty coverable patch: %d", code)
	}
}

func mustRun(t *testing.T, dir string, name string, args ...string) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %v: %v\n%s", name, args, err, out)
	}
}

func mustOutput(t *testing.T, dir string, name string, args ...string) string {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s %v: %v", name, args, err)
	}
	return string(out)
}
