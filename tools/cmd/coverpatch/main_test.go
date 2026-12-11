package main

import (
	"os"
	"os/exec"
	"testing"
)

func TestMainMissingBaseExits(t *testing.T) {
	if os.Getenv("GROOT_COVERPATCH_MAIN") == "1" {
		os.Args = []string{"coverpatch"}
		main()
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestMainMissingBaseExits$")
	cmd.Env = append(os.Environ(), "GROOT_COVERPATCH_MAIN=1")
	err := cmd.Run()
	if err == nil {
		t.Fatal("expected main to exit non-zero when -base is missing")
	}
}
