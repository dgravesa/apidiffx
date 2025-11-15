package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/dgravesa/apidiffx/pkg/apidiffx"
)

var (
	path    = flag.String("p", ".", "path to directory containing go.mod")
	cmp     = flag.String("compare", "latest", "module version to compare against")
	changeL = flag.String("changes", "any", "type of changes to display")
	errL    = flag.String("error", "none", "condition to exit with non-zero status code")
)

func exit(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

func init() {
	flag.Parse()

	// validate change level flag
	switch *changeL {
	case "breaking", "any":
		break
	default:
		exit(errors.New(`change level must be "breaking" or "any"`))
	}
}

func main() {
	var errs []error

	// generate report
	report, err := apidiffx.Run(apidiffx.Config{
		Path:           *path,
		CompareVersion: *cmp,
		ErrorLevel:     *errL,
	})
	errs = append(errs, err)

	// print changes
	switch *changeL {
	case "breaking":
		errs = append(errs, report.TextIncompatible(os.Stdout, true))
	default:
		errs = append(errs, report.Text(os.Stdout))
	}

	exit(errors.Join(errs...))
}
