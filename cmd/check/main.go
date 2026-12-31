// Command check runs the Resume Checker: it links a Resume's Evidence Units
// to the Requirements of an extract result and prints the coverage JSON
// (coverage schema v1).
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/dphbfs/fast-resume-scoring/internal/adapter/cli"
	"github.com/dphbfs/fast-resume-scoring/internal/adapter/pdftext"
	"github.com/dphbfs/fast-resume-scoring/internal/platform/config"
)

// version is set by the release build.
var version = "dev"

func main() {
	pdftext.MaybeRunChild() // a PDF Resume is read in a child process
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if cli.PrintVersion(args, version, os.Stdout) {
		return cli.ExitOK
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Usage needs no config, so -h works without an API key.
	if cli.WantsHelp(args) {
		cli.NewCheckApp(nil, nil, nil, config.Run{}).Run(ctx, args, os.Stdout, os.Stderr)
		return cli.ExitOK
	}

	app, err := initApp()
	if err != nil {
		fmt.Fprintln(os.Stderr, "check:", err)
		return cli.ExitError
	}
	return app.Run(ctx, args, os.Stdout, os.Stderr)
}
