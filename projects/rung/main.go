// Command rung selects a model and effort for a unit of work.
package main

import (
	"context"
	"os"
	"os/signal"

	"github.com/duplicateguid/rung/projects/rung/cmd"
)

func main() {
	os.Exit(run(os.Args[1:], cmd.Streams{In: os.Stdin, Out: os.Stdout, Err: os.Stderr}))
}

func run(args []string, streams cmd.Streams) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	return cmd.Run(ctx, args, streams)
}
