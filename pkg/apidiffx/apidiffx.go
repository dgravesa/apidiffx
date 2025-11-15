package apidiffx

import (
	"encoding/json"
	"errors"
	"fmt"
	"go/types"
	"os"
	"os/exec"

	"golang.org/x/exp/apidiff"
	"golang.org/x/tools/go/packages"
)

type Config struct {
	Path string

	CompareVersion string

	ErrorLevel string
}

var defaultConfig = Config{
	Path:           ".",
	CompareVersion: "latest",
	ErrorLevel:     "none",
}

func Run(cfg Config) (apidiff.Report, error) {
	effCfg, err := validateConfig(cfg)
	if err != nil {
		return apidiff.Report{}, err
	}

	tpkgsL, modpathL, err := listPackagesInPath(effCfg.Path)
	if err != nil {
		return apidiff.Report{}, fmt.Errorf("list packages: %w", err)
	}

	baseVerPath, err := downloadModVerToCache(modpathL, effCfg.CompareVersion)
	if err != nil {
		return apidiff.Report{}, fmt.Errorf("mod download: %w", err)
	}

	tpkgsB, modpathB, err := listPackagesInPath(baseVerPath)
	if err != nil {
		return apidiff.Report{}, fmt.Errorf("list packages: %w", err)
	}

	// generate report
	report := apidiff.ModuleChanges(&apidiff.Module{
		Path:     modpathB,
		Packages: tpkgsB,
	}, &apidiff.Module{
		Path:     modpathL,
		Packages: tpkgsL,
	})

	return report, getReportError(report, cfg.ErrorLevel)
}

var ErrInvalidErrorLevel = errors.New(`error level must be "none", "breaking", or "any"`)

func validateConfig(cfg Config) (Config, error) {
	var errs []error

	effCfg := defaultConfig

	if cfg.Path != "" {
		effCfg.Path = cfg.Path
	}

	if cfg.CompareVersion != "" {
		effCfg.CompareVersion = cfg.CompareVersion
	}

	// validate error level flag
	switch cfg.ErrorLevel {
	case "":
		// use default value
		break
	case "none", "breaking", "any":
		// accepted values
		effCfg.ErrorLevel = cfg.ErrorLevel
	default:
		errs = append(errs, ErrInvalidErrorLevel)
	}

	return effCfg, errors.Join(errs...)
}

var ErrNoPackagesFound = errors.New("no packages found")

func listPackagesInPath(path string) (tpkgs []*types.Package, modpath string, err error) {
	wd, err := os.Getwd()
	if err != nil {
		return nil, "", err
	}
	// change back to working directory after func execution completes
	defer func() {
		err = errors.Join(os.Chdir(wd), err)
	}()

	if err := os.Chdir(path); err != nil {
		return nil, "", err
	}

	// load info from all packages in the module
	pkgs, err := packages.Load(&packages.Config{Mode: packages.LoadTypes |
		packages.NeedName | packages.NeedTypes | packages.NeedImports | packages.NeedDeps | packages.NeedModule,
	}, "./...")
	if err != nil {
		return nil, "", err
	}

	// needed to avoid index error below
	if len(pkgs) == 0 {
		return nil, "", ErrNoPackagesFound
	}

	modpath = pkgs[0].Module.Path

	// convert from []*packages.Package to []*types.Package
	var errs []error
	for _, p := range pkgs {
		if len(p.Errors) > 0 {
			for _, perr := range p.Errors {
				errs = append(errs, perr)
			}
			continue
		}
		tpkgs = append(tpkgs, p.Types)
	}

	return tpkgs, modpath, errors.Join(errs...)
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
			// return original error if unmarshal fails, as well as unmarshal error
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

var (
	ErrChangesDetected         = errors.New("changes detected")
	ErrBreakingChangesDetected = errors.New("breaking changes detected")
)

func getReportError(report apidiff.Report, errorLevel string) error {
	switch errorLevel {
	case "breaking":
		for _, chg := range report.Changes {
			if !chg.Compatible {
				return ErrBreakingChangesDetected
			}
		}

	case "any":
		if len(report.Changes) > 0 {
			return ErrChangesDetected
		}
	}
	return nil
}
