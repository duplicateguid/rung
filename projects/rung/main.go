// Command rung selects a model and effort for a unit of work.
package main

import (
	"fmt"
	"os"

	"github.com/duplicateguid/rung/projects/rung/cmd"
)

func main() {
	_, _ = fmt.Fprintln(os.Stdout, cmd.VersionLine())
}
