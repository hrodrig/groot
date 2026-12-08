package collector

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCapturePerms_constants(t *testing.T) {
	if captureDirPerm != 0o700 {
		t.Fatalf("captureDirPerm=%o want 0700", captureDirPerm)
	}
	if captureFilePerm != 0o600 {
		t.Fatalf("captureFilePerm=%o want 0600", captureFilePerm)
	}
}

func TestWriteCaptureFile_mode(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "ns")
	if err := os.MkdirAll(sub, captureDirPerm); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(sub, "pod.log")
	if err := os.WriteFile(target, []byte("x"), captureFilePerm); err != nil {
		t.Fatal(err)
	}
	di, err := os.Stat(sub)
	if err != nil {
		t.Fatal(err)
	}
	if di.Mode().Perm() != 0o700 {
		t.Fatalf("dir mode=%o want 0700", di.Mode().Perm())
	}
	fi, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("file mode=%o want 0600", fi.Mode().Perm())
	}
}
