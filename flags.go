package main

import (
	"errors"
	"flag"
	"fmt"
	"path/filepath"
	"strings"
)

type flagVals struct {
	goModFiles   string
	coverProfile string
	outDir       string
	tags         string
	noBrowser    bool
	httpServer   bool
	sortOrder    sortOrder
}

// flags parses command line flags.
func flags(fs *flag.FlagSet, args []string, isChild bool) (*flagVals, error) {
	fs.Usage = func() {
		fmt.Fprintf(fs.Output(), "%s usage:\n\n", filepath.Base(fs.Name()))
		fs.PrintDefaults()
		fmt.Fprintln(fs.Output())
	}

	var goModFiles, coverProfile, outDir, tags string
	var noBrowser,  httpServer                 bool
	var sortOrder                              sortOrder

	fs.StringVar(&goModFiles,   "gomod",        "go.mod", "path to a go.work file or a comma-delimited list of go.mod paths")
	fs.StringVar(&coverProfile, "coverprofile", "",       "path to the coverage profile file")
	fs.StringVar(&outDir,       "outdir",       "",       "path where HTML files will be written")
	fs.StringVar(&tags,         "tags",         "",       "comma-delimited list of build tags active when the coverage profile was generated")
	fs.BoolVar(  &noBrowser,    "n",            false,    "suppress opening the browser (overrides -s)")
	fs.BoolVar(  &httpServer,   "s",            false,    "serve the generated HTML via an HTTP server")
	fs.Var(      &sortOrder,    "order",                  fmt.Sprintf("per-file coverage stdout rows sort order (default %q)", sortOrder))

	if err := fs.Parse(args); err != nil {
		return nil, err
	}

	if coverProfile == "" && !isChild {
		fs.Usage()
		return nil, errors.New("no value specified for -coverprofile")
	}

	if outDir == "" {
		fs.Usage()
		return nil, errors.New("no value specified for -outdir")
	}

	if httpServer && (outDir == "/dev/null" || strings.EqualFold(outDir, "nul")) {
		fs.Usage()
		return nil, errors.New("-s cannot be used when -outdir is not a regular directory")
	}

	if len(fs.Args()) > 0 {
		fmt.Fprintf(fs.Output(), "ignored arguments: %s\n", strings.Join(fs.Args(), ", "))
	}

	fv := &flagVals{
		goModFiles:   goModFiles,
		coverProfile: coverProfile,
		outDir:       outDir,
		tags:         tags,
		noBrowser:    noBrowser,
		httpServer:   httpServer,
		sortOrder:    sortOrder,
	}

	return fv, nil
}

// filterArgs discards any arguments up to and including "--".
func filterArgs(args []string) []string {
	for i, arg := range args {
		if arg == "--" {
			args = args[i + 1:]
			break
		}
	}
	return args
}
