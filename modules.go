package main

import (
	"context"
	"fmt"
	"net/url"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/mod/modfile"
)

// registerModPaths resolves each specified go.work or go.mod file (expanding
// go.work files into their constituent go.mod paths), sets goModFiles to the
// resolved list, and appends each module path to modPaths.
func (rg *reportGenerator) registerModPaths(goModFiles string) error {
	var resolvedGoModFiles []string
	for _, file := range splitGoModFiles(goModFiles) {
		paths, err := rg.goModPaths(file)
		if err != nil { return err }
		resolvedGoModFiles = append(resolvedGoModFiles, paths...)
		for _, p := range paths {
			if err := rg.registerModPath(p); err != nil {
				return err
			}
		}
	}

	if len(resolvedGoModFiles) == 0 {
		return fmt.Errorf("cannot resolve %q", goModFiles)
	}

	rg.goModFiles = resolvedGoModFiles
	return nil
}

// goModPaths returns the paths of the go.mod files associated with file.
//
// If file is a go.work file, it returns the path to the go.mod file of
// each module in its use directives; otherwise it returns file itself.
func (rg *reportGenerator) goModPaths(file string) ([]string, error) {
	if !strings.HasSuffix(file, ".work") {
		return []string{file}, nil
	}

	data, err := rg.fsys.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("cannot read %q: %w", file, err)
	}

	workFile, err := modfile.ParseWork(file, data, nil)
	if err != nil {
		return nil, fmt.Errorf("cannot parse %q: %w", file, err)
	}

	paths := make([]string, len(workFile.Use))
	for i, use := range workFile.Use {
		paths[i] = filepath.Join(filepath.Dir(file), use.Path, "go.mod")
	}

	return paths, nil
}

// registerModPath parses a go.mod file and appends its module path to modPaths.
func (rg *reportGenerator) registerModPath(goModFile string) error {
	data, err := rg.fsys.ReadFile(goModFile)
	if err != nil {
		return fmt.Errorf("cannot read %q: %w", goModFile, err)
	}

	goMod, err := modfile.Parse(goModFile, data, nil)
	if err != nil {
		return fmt.Errorf("cannot parse %q: %w", goModFile, err)
	}
	if goMod.Module == nil {
		return fmt.Errorf("%q contains no module directive", goModFile)
	}

	rg.modPaths = append(rg.modPaths, goMod.Module.Mod.Path)
	return nil
}

// resolveRepoURL determines the repository URL for the Go module
// by reading the git remote origin and normalizing it to an HTTP(S) URL,
// falling back to the module path if no remote is configured.
func (rg *reportGenerator) resolveRepoURL(ctx context.Context, runner runner) {
	if len(rg.modPaths) > 1 { return } // repoURL unused in multi-module mode
	cmd      := exec.CommandContext(ctx, "git", "config", "--get", "remote.origin.url")
	cmd.Dir   = filepath.Dir(rg.goModFiles[0])
	out, err := runner.Output(cmd)
	if err != nil {
		// fallback: module path is a valid URL; vanity URLs resolve via go-import:
		//   - go.dev/ref/mod#vcs-find
		//   - pkg.go.dev/cmd/go#hdr-Fully_qualified_import_paths
		rg.repoURL = "https://" + rg.modPaths[0]
		return
	}

	originURL := strings.TrimSpace(string(out))

	var u *url.URL
	if strings.Contains(originURL, "://") {
		u, err  = url.Parse(originURL)
		if err != nil {
			rg.repoURL = "https://" + rg.modPaths[0]
			return
		}
		originURL = u.Scheme + "://" + u.Host + u.Path   // preserve port (same protocol)
		if u.Scheme != "http" && u.Scheme != "https" {
			originURL = "https://" + u.Hostname() + u.Path // drop port (different protocol)
		}
	} else { // SCP-style: user@host:path (no scheme)
		atIdx := strings.LastIndex(originURL, "@")
		if atIdx != -1 {
			originURL = originURL[atIdx + 1:]
		}
		colonIdx := strings.Index(originURL, ":")
		if colonIdx != -1 {
			originURL = "https://" + originURL[:colonIdx] + "/" + originURL[colonIdx + 1:]
		} else {
			rg.repoURL = "https://" + rg.modPaths[0] // local path (e.g., /srv/repos/foo) - not a valid URL
			return
		}
	}

	rg.repoURL = strings.TrimSuffix(strings.TrimSuffix(originURL, "/"), ".git")
}

// splitGoModFiles splits the comma-delimited list of
// user-specified go.mod files into a string slice.
func splitGoModFiles(s string) []string {
	files := strings.Split(s, ",")
	for i, f := range files {
		files[i] = filepath.Clean(f)
	}
	return files
}
