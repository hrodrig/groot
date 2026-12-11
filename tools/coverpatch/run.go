package coverpatch

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"
)

// absPath resolves the repository root. Tests replace it to cover the error path.
var absPath = filepath.Abs

// Run is the CLI entrypoint. Returns process exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("coverpatch", flag.ContinueOnError)
	fs.SetOutput(stderr)
	profile := fs.String("profile", "coverage.out", "go coverprofile path")
	base := fs.String("base", "", "git base commit/ref for patch (required)")
	minPct := fs.Float64("min", 80, "minimum patch coverage percent")
	repo := fs.String("C", ".", "repository root")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if strings.TrimSpace(*base) == "" {
		fmt.Fprintln(stderr, "coverpatch: -base is required")
		return 2
	}

	root, err := absPath(*repo)
	if err != nil {
		fmt.Fprintf(stderr, "coverpatch: %v\n", err)
		return 2
	}
	mod, err := ModulePath(root)
	if err != nil {
		fmt.Fprintf(stderr, "coverpatch: %v\n", err)
		return 2
	}
	prof, err := ParseProfile(*profile, mod)
	if err != nil {
		fmt.Fprintf(stderr, "coverpatch: parse profile: %v\n", err)
		return 2
	}
	changed, err := ChangedLines(root, *base)
	if err != nil {
		fmt.Fprintf(stderr, "coverpatch: changed lines: %v\n", err)
		return 2
	}
	res := Evaluate(prof, changed)
	pct := res.Pct()
	fmt.Fprintf(stdout, "Patch coverage: %.1f%% (%d/%d coverable statements in patch; minimum %.0f%%)\n",
		pct, res.Covered, res.Coverable, *minPct)
	if res.Coverable == 0 {
		fmt.Fprintln(stdout, "No coverable statements in patch; gate passes.")
		return 0
	}
	if pct+1e-9 < *minPct {
		fmt.Fprintf(stderr, "Error: patch coverage %.1f%% is below %.0f%% — add tests for changed code\n", pct, *minPct)
		return 1
	}
	return 0
}
