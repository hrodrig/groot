package collector

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRedactCaptureLogs_replacesSecrets(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "default", "pod.log")
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		t.Fatal(err)
	}
	content := "line1\npassword=supersecret\nBearer abc.def.ghi\n"
	if err := os.WriteFile(logPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := RedactCaptureLogs(dir, nil); err != nil {
		t.Fatal(err)
	}
	out, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if strings.Contains(s, "supersecret") || strings.Contains(s, "abc.def.ghi") {
		t.Fatalf("secrets not redacted: %q", s)
	}
	if !strings.Contains(s, "password="+redactedToken) {
		t.Fatalf("expected key preserved: %q", s)
	}
	if !strings.Contains(s, "Bearer "+redactedToken) {
		t.Fatalf("expected Bearer redacted: %q", s)
	}
}

func TestRedactCaptureLogs_contractPatterns(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "app.log")
	content := strings.Join([]string{
		`Authorization: Bearer eyJhbGciOiJIUzI1NiJ9.payload.sig`,
		`{"token":"abc"}`,
		`password: "hunter2 extra"`,
		`DB_PASSWORD=x`,
		`postgres://usuario:clave@db.example:5432/app`,
		`AWS_ACCESS_KEY_ID=AKIAIOSFODNN7EXAMPLE`,
		`Authorization: Basic dXNlcjpwYXNz`,
	}, "\n")
	if err := os.WriteFile(logPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := RedactCaptureLogs(dir, nil); err != nil {
		t.Fatal(err)
	}
	out, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	for _, secret := range []string{
		"eyJhbGciOiJIUzI1NiJ9.payload.sig",
		`"abc"`,
		"hunter2 extra",
		"=x\n",
		":clave@",
		"AKIAIOSFODNN7EXAMPLE",
		"dXNlcjpwYXNz",
	} {
		if strings.Contains(s, secret) {
			t.Fatalf("secret %q still present in %q", secret, s)
		}
	}
	if !strings.Contains(s, "DB_PASSWORD="+redactedToken) {
		t.Fatalf("expected DB_PASSWORD key preserved: %q", s)
	}
	if !strings.Contains(s, `"token":"`+redactedToken+`"`) {
		t.Fatalf("expected JSON token key preserved: %q", s)
	}
}

func TestRedactCaptureLogs_textAndResources(t *testing.T) {
	dir := t.TempDir()
	txt := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(txt, []byte("password=keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	res := filepath.Join(dir, "default", "resources.txt")
	if err := os.MkdirAll(filepath.Dir(res), 0o755); err != nil {
		t.Fatal(err)
	}
	body := `{
  "env": [
    {"name": "DB_PASSWORD", "value": "literal-secret"},
    {"name": "PLAIN", "value": "also-gone"}
  ],
  "annotations": {
    "kubectl.kubernetes.io/last-applied-configuration": "{\"secret\":\"yes\"}"
  }
}`
	if err := os.WriteFile(res, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := RedactCaptureLogs(dir, nil); err != nil {
		t.Fatal(err)
	}
	outTxt, _ := os.ReadFile(txt)
	if strings.Contains(string(outTxt), "keep") {
		t.Fatalf(".txt should be redacted: %q", outTxt)
	}
	outRes, _ := os.ReadFile(res)
	s := string(outRes)
	if strings.Contains(s, "literal-secret") || strings.Contains(s, "also-gone") || strings.Contains(s, `"secret":"yes"`) {
		t.Fatalf("resources.txt still has secrets: %q", s)
	}
	if !strings.Contains(s, `"value": "`+redactedToken+`"`) && !strings.Contains(s, `"value":"`+redactedToken+`"`) {
		t.Fatalf("expected env value redacted: %q", s)
	}
}

func TestRedactCaptureLogs_skipsBinaryExt(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "blob.bin")
	if err := os.WriteFile(bin, []byte("password=keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := RedactCaptureLogs(dir, nil); err != nil {
		t.Fatal(err)
	}
	out, _ := os.ReadFile(bin)
	if string(out) != "password=keep" {
		t.Fatalf("non-text file changed: %q", out)
	}
}

func TestRedactCaptureLogs_skipsSymlink(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "outside.log")
	secret := "password=outside-secret\n"
	if err := os.WriteFile(outside, []byte(secret), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "trap.log")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	if err := RedactCaptureLogs(dir, nil); err != nil {
		t.Fatal(err)
	}
	out, err := os.ReadFile(outside)
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != secret {
		t.Fatalf("symlink target was rewritten: %q", out)
	}
}

func TestRedactCaptureLogs_invalidPattern(t *testing.T) {
	dir := t.TempDir()
	err := RedactCaptureLogs(dir, []string{"("})
	if err == nil {
		t.Fatal("expected error for invalid regex")
	}
}
