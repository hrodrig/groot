package collector

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const redactedToken = "[REDACTED]"

// redactRule applies a regex with a replacement that may use submatch groups ($1…).
type redactRule struct {
	re   *regexp.Regexp
	repl string
}

// Built-in rules keep the secret *key* when possible and redact the value.
// Order matters: more specific JSON / URI patterns before broad key=value forms.
var defaultRedactRules = []redactRule{
	// JSON object keys: {"token":"abc"} / "password": "hunter2 extra"
	{
		re:   regexp.MustCompile(`(?i)("(?:password|passwd|secret|token|api[_-]?key|authorization|aws_access_key_id|aws_secret_access_key|private_key)"\s*:\s*)"(?:\\.|[^"\\])*"`),
		repl: `${1}"` + redactedToken + `"`,
	},
	// URI userinfo: postgres://user:pass@host
	{
		re:   regexp.MustCompile(`(?i)([a-z][a-z0-9+.-]*://[^:/?\s#]+:)[^@\s]+@`),
		repl: `${1}` + redactedToken + `@`,
	},
	// Authorization: Basic …
	{
		re:   regexp.MustCompile(`(?i)(Authorization:\s*Basic\s+)\S+`),
		repl: `${1}` + redactedToken,
	},
	// Bearer tokens (leave the "Bearer " prefix)
	{
		re:   regexp.MustCompile(`(?i)(Bearer\s+)\S+`),
		repl: `${1}` + redactedToken,
	},
	// PEM private key blocks
	{
		re:   regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----[\s\S]*?-----END [A-Z0-9 ]*PRIVATE KEY-----`),
		repl: redactedToken,
	},
	// ENV-style and key: value — keep key name (DB_PASSWORD=x → DB_PASSWORD=[REDACTED])
	{
		re:   regexp.MustCompile(`(?i)\b([A-Za-z_][A-Za-z0-9_]*(?:password|passwd|secret|token|api[_-]?key)[A-Za-z0-9_]*)\b(\s*[:=]\s*)(?:"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|\S+)`),
		repl: `${1}${2}` + redactedToken,
	},
	// Standalone password=/secret=/authorization: forms without the key substring above
	{
		re:   regexp.MustCompile(`(?i)\b(password|passwd|secret|token|api[_-]?key|authorization|aws_access_key_id|aws_secret_access_key|private_key)\b(\s*[:=]\s*)(?:"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|\S+)`),
		repl: `${1}${2}` + redactedToken,
	},
}

// resources.txt-only: clear container env values and last-applied blobs that regex
// key names may miss.
var resourcesExtraRules = []redactRule{
	{
		re:   regexp.MustCompile(`("value"\s*:\s*)"(?:\\.|[^"\\])*"`),
		repl: `${1}"` + redactedToken + `"`,
	},
	{
		re:   regexp.MustCompile(`("kubectl\.kubernetes\.io/last-applied-configuration"\s*:\s*)"(?:\\.|[^"\\])*"`),
		repl: `${1}"` + redactedToken + `"`,
	},
}

var redactTextExt = map[string]struct{}{
	".log": {},
	".txt": {},
	".tsv": {},
}

// RedactCaptureLogs scans collected text captures under root and replaces likely
// secret values. Invalid extraPatterns fail closed (error returned, no partial
// opt-out of built-in rules).
func RedactCaptureLogs(root string, extraPatterns []string) error {
	rules := append([]redactRule{}, defaultRedactRules...)
	for _, raw := range extraPatterns {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		re, err := regexp.Compile(raw)
		if err != nil {
			return fmt.Errorf("invalid redact pattern %q: %w", raw, err)
		}
		rules = append(rules, redactRule{re: re, repl: redactedToken})
	}

	rootFS, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer rootFS.Close()

	return filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		// Skip symlinks: following them could rewrite files outside the capture tree.
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(d.Name()))
		if _, ok := redactTextExt[ext]; !ok {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		data, err := rootFS.ReadFile(rel)
		if err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}
		out := applyRedactRules(string(data), rules)
		if strings.EqualFold(d.Name(), "resources.txt") {
			out = applyRedactRules(out, resourcesExtraRules)
		}
		if out == string(data) {
			return nil
		}
		if err := rootFS.WriteFile(rel, []byte(out), captureFilePerm); err != nil {
			return fmt.Errorf("write %s: %w", path, err)
		}
		return nil
	})
}

func applyRedactRules(in string, rules []redactRule) string {
	out := in
	for _, rule := range rules {
		out = rule.re.ReplaceAllString(out, rule.repl)
	}
	return out
}
