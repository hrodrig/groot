// Command coverpatch fails when changed coverable statements are below a minimum %.
package main

import (
	"os"

	"github.com/hrodrig/groot/tools/coverpatch"
)

func main() {
	os.Exit(coverpatch.Run(os.Args[1:], os.Stdout, os.Stderr))
}
