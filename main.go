package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/types"
	"os"
	"os/exec"

	"golang.org/x/exp/apidiff"
	"golang.org/x/tools/go/packages"
)

var (
	path    = flag.String("p", ".", "path to directory containing go.mod")
	cmp     = flag.String("compare", "latest", "module version to compare against")
	changeL = flag.String("changes", "any", "type of changes to display")
	errL    = flag.String("error", "none", "condition to exit with non-zero status code")
)

func dieOnErr(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func init() {
	flag.Parse()

	// validate change level flag
	switch *changeL {
	case "breaking", "any":
		break
	default:
		dieOnErr(fmt.Errorf(`usage: changes flag must be "breaking" or "any"`))
	}

	// validate error level flag
	switch *errL {
	case "none", "breaking", "any":
		break
	default:
		dieOnErr(fmt.Errorf(`usage: error flag must be one of "none", "breaking", or "any"`))
	}
}

func main() {
	// generate report
	report, err := compareCurrentModToVer(*path, *cmp)
	dieOnErr(err)

	// print changes
	switch *changeL {
	case "breaking":
		dieOnErr(report.TextIncompatible(os.Stdout, true))
	default:
		dieOnErr(report.Text(os.Stdout))
	}

	os.Exit(getExitCode(report, *errL))
}

func compareCurrentModToVer(path string, baseVer string) (*apidiff.Report, error) {
	tpkgs, modpath, err := listPackagesInPath(path)
	if err != nil {
		return nil, fmt.Errorf("list packages: %w", err)
	}

	baseVerPath, err := downloadModVerToCache(modpath, baseVer)
	if err != nil {
		return nil, fmt.Errorf("mod download: %w", err)
	}

	tpkgsB, modpathB, err := listPackagesInPath(baseVerPath)
	if err != nil {
		return nil, fmt.Errorf("list packages: %w", err)
	}

	report := apidiff.ModuleChanges(
		&apidiff.Module{Path: modpathB, Packages: tpkgsB},
		&apidiff.Module{Path: modpath, Packages: tpkgs})

	return &report, nil
}

func listPackagesInPath(path string) (tpkgs []*types.Package, modpath string, err error) {
	wd, err := os.Getwd()
	if err != nil {
		return nil, "", err
	}
	// change back to working directory after func execution completes
	defer func() {
		err = os.Chdir(wd)
	}()

	if err := os.Chdir(path); err != nil {
		return nil, "", err
	}

	pkgs, err := packages.Load(&packages.Config{Mode: packages.LoadTypes |
		packages.NeedName | packages.NeedTypes | packages.NeedImports | packages.NeedDeps | packages.NeedModule,
	}, "./...")
	if err != nil {
		return nil, "", err
	}

	if len(pkgs) == 0 {
		return nil, "", fmt.Errorf("no packages found")
	}

	modpath = pkgs[0].Module.Path

	// convert to *types.Package
	for _, p := range pkgs {
		if len(p.Errors) > 0 {
			var errs []error
			for _, perr := range p.Errors {
				errs = append(errs, perr)
			}
			dieOnErr(errors.Join(errs...))
		}
		tpkgs = append(tpkgs, p.Types)
	}

	return
}

// downloadModVerToCache downloads the given module version to the mod cache.
func downloadModVerToCache(modpath, version string) (moddir string, err error) {
	// using "go mod download" as a quick and easy solution
	c := exec.Command("go", "mod", "download", "-json", fmt.Sprintf("%s@%s", modpath, version))
	cout, err := c.Output()

	if err != nil {
		var out struct {
			Error string
		}
		// attempt to retrieve error message from json
		if jerr := json.Unmarshal(cout, &out); jerr != nil {
			// return original error if unmarshal fails
			return "", errors.Join(err, fmt.Errorf("json unmarshal: %w", jerr))
		}
		// return "Error" field from json output
		return "", errors.New(out.Error)
	}

	// retrieve "Dir" field from json output
	var out struct {
		Dir string
	}
	err = json.Unmarshal(cout, &out)
	if err != nil {
		return "", err
	}
	return out.Dir, nil
}

// getExitCode returns a 0 or 1 exit code depending on the configured error level
// and the given diff report.
func getExitCode(report *apidiff.Report, errL string) int {
	switch errL {
	case "breaking":
		for _, chg := range report.Changes {
			if !chg.Compatible {
				return 1
			}
		}
	case "any":
		if len(report.Changes) > 0 {
			return 1
		}
	}
	return 0
}
