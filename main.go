package main

import (
	"errors"
	"fmt"
	"os"
	"runtime/debug"

	"github.com/uteamup/cli/cmd"
	"github.com/uteamup/cli/internal/autobug"
	clierrors "github.com/uteamup/cli/internal/errors"
	"github.com/uteamup/cli/internal/logging"
)

// Build-time variables set by goreleaser ldflags.
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

func main() {
	defer func() {
		if r := recover(); r != nil {
			autobug.ReportPanic(r, debug.Stack())
			fmt.Fprintf(os.Stderr, "Fatal error: %s\n", logging.SafeDiagnostic(fmt.Sprint(r)))
			os.Exit(2)
		}
	}()

	cmd.SetBuildInfo(version, commit, date)
	if err := cmd.Execute(); err != nil {
		var exitErr *clierrors.ExitCodeError
		if errors.As(err, &exitErr) {
			os.Exit(exitErr.Code)
		}
		fmt.Fprintln(os.Stderr, "Error:", logging.SafeDiagnostic(err.Error()))
		os.Exit(1)
	}
}
