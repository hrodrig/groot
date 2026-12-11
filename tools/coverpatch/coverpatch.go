package coverpatch

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// Block is one coverprofile entry (statement range + hit count).
type Block struct {
	StartLine int
	EndLine   int
	NumStmt   int
	Count     int
}

// Result is the patch coverage summary.
type Result struct {
	Coverable int
	Covered   int
}

// Pct returns covered/coverable as a percentage, or 100 when there are no coverable lines.
func (r Result) Pct() float64 {
	if r.Coverable == 0 {
		return 100
	}
	return 100 * float64(r.Covered) / float64(r.Coverable)
}

// ParseProfile loads a go coverprofile into file → blocks.
// Keys are repository-relative paths (module prefix stripped when modulePath is set).
func ParseProfile(path, modulePath string) (map[string][]Block, error) {
	f, err := os.Open(path) // #nosec G304 -- path is the coverage profile supplied to this tool
	if err != nil {
		return nil, err
	}
	defer f.Close()

	out := make(map[string][]Block)
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if line == "" || strings.HasPrefix(line, "mode:") {
			continue
		}
		file, start, end, numStmt, count, err := parseProfileLine(line)
		if err != nil {
			return nil, err
		}
		rel := file
		if modulePath != "" {
			if rest, ok := strings.CutPrefix(file, modulePath+"/"); ok {
				rel = rest
			}
		}
		rel = filepath.ToSlash(rel)
		out[rel] = append(out[rel], Block{
			StartLine: start,
			EndLine:   end,
			NumStmt:   numStmt,
			Count:     count,
		})
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func parseProfileLine(line string) (file string, start, end, numStmt, count int, err error) {
	// file.go:startLine.startCol,endLine.endCol numStmt count
	parts := strings.Fields(line)
	if len(parts) != 3 {
		return "", 0, 0, 0, 0, fmt.Errorf("coverprofile: bad line %q", line)
	}
	numStmt, err = strconv.Atoi(parts[1])
	if err != nil {
		return "", 0, 0, 0, 0, fmt.Errorf("coverprofile numStmt: %w", err)
	}
	count, err = strconv.Atoi(parts[2])
	if err != nil {
		return "", 0, 0, 0, 0, fmt.Errorf("coverprofile count: %w", err)
	}
	filePart, rangePart, ok := strings.Cut(parts[0], ":")
	if !ok {
		return "", 0, 0, 0, 0, fmt.Errorf("coverprofile: missing ':' in %q", line)
	}
	startStr, endStr, ok := strings.Cut(rangePart, ",")
	if !ok {
		return "", 0, 0, 0, 0, fmt.Errorf("coverprofile: missing range in %q", line)
	}
	start, err = atoiBeforeDot(startStr)
	if err != nil {
		return "", 0, 0, 0, 0, err
	}
	end, err = atoiBeforeDot(endStr)
	if err != nil {
		return "", 0, 0, 0, 0, err
	}
	return filePart, start, end, numStmt, count, nil
}

func atoiBeforeDot(s string) (int, error) {
	before, _, _ := strings.Cut(s, ".")
	n, err := strconv.Atoi(before)
	if err != nil {
		return 0, fmt.Errorf("coverprofile line number %q: %w", s, err)
	}
	return n, nil
}

// ChangedLines returns added line numbers per path from `git diff -U0 base...HEAD`.
// Only .go files that are not *_test.go are included.
func ChangedLines(repoRoot, base string) (map[string]map[int]struct{}, error) {
	cmd := exec.Command("git", "-C", repoRoot, "diff", "-U0", "--diff-filter=AM", base+"...HEAD") // #nosec G204 -- fixed git argv; base is a CI ref
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return nil, fmt.Errorf("git diff: %w: %s", err, strings.TrimSpace(string(ee.Stderr)))
		}
		return nil, err
	}
	return ParseUnifiedDiff(string(out))
}

// ParseUnifiedDiff extracts added lines from a unified diff (-U0 style).
func ParseUnifiedDiff(diff string) (map[string]map[int]struct{}, error) {
	result := make(map[string]map[int]struct{})
	var file string
	var newLine int
	sc := bufio.NewScanner(strings.NewReader(diff))
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "+++ b/"):
			file = coverableDiffPath(line)
		case strings.HasPrefix(line, "@@ ") && file != "":
			n, err := hunkNewStart(line)
			if err != nil {
				return nil, err
			}
			newLine = n
		case file != "":
			newLine = applyDiffBodyLine(result, file, line, newLine)
		}
	}
	return result, sc.Err()
}

func coverableDiffPath(plusPlusLine string) string {
	file := strings.TrimPrefix(plusPlusLine, "+++ b/")
	if !isCoverableGo(file) {
		return ""
	}
	return file
}

func hunkNewStart(hunkLine string) (int, error) {
	plus := strings.SplitN(hunkLine, "+", 2)
	if len(plus) < 2 {
		return 0, nil
	}
	rest := strings.Fields(plus[1])
	if len(rest) == 0 {
		return 0, nil
	}
	startStr, _, _ := strings.Cut(rest[0], ",")
	n, err := strconv.Atoi(startStr)
	if err != nil {
		return 0, fmt.Errorf("diff hunk %q: %w", hunkLine, err)
	}
	return n, nil
}

// applyDiffBodyLine records added lines and returns the next new-file line number.
func applyDiffBodyLine(result map[string]map[int]struct{}, file, line string, newLine int) int {
	switch {
	case strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++"):
		if result[file] == nil {
			result[file] = make(map[int]struct{})
		}
		result[file][newLine] = struct{}{}
		return newLine + 1
	case strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "---"):
		return newLine
	case strings.HasPrefix(line, " "):
		return newLine + 1
	default:
		return newLine
	}
}

func isCoverableGo(path string) bool {
	path = filepath.ToSlash(path)
	if !strings.HasSuffix(path, ".go") {
		return false
	}
	if strings.HasSuffix(path, "_test.go") {
		return false
	}
	if filepath.Base(path) == "doc.go" {
		return false
	}
	// CI helpers under tools/ are gated by their own unit tests, not the
	// product patch floor (avoids chicken-and-egg when landing coverpatch itself).
	if path == "tools" || strings.HasPrefix(path, "tools/") {
		return false
	}
	return true
}

// Evaluate counts changed source lines that appear in the coverprofile.
// A one-line edit must not charge the whole enclosing function's NumStmt
// (that false-fails small patches in large untested helpers).
func Evaluate(profile map[string][]Block, changed map[string]map[int]struct{}) Result {
	var r Result
	for file, lines := range changed {
		blocks := profile[filepath.ToSlash(file)]
		if len(blocks) == 0 || len(lines) == 0 {
			continue
		}
		for line := range lines {
			covered, ok := lineCoverage(blocks, line)
			if !ok {
				continue
			}
			r.Coverable++
			if covered {
				r.Covered++
			}
		}
	}
	return r
}

func lineCoverage(blocks []Block, line int) (covered bool, ok bool) {
	for _, b := range blocks {
		if line < b.StartLine || line > b.EndLine {
			continue
		}
		ok = true
		if b.Count > 0 {
			return true, true
		}
	}
	return false, ok
}

// ModulePath returns the module path from go.mod in repoRoot.
func ModulePath(repoRoot string) (string, error) {
	data, err := os.ReadFile(filepath.Join(repoRoot, "go.mod")) // #nosec G304 -- reads go.mod from the repository root
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if rest, ok := strings.CutPrefix(line, "module "); ok {
			return strings.TrimSpace(rest), nil
		}
	}
	return "", fmt.Errorf("module path not found in go.mod")
}
