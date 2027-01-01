package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/mod/modfile"
)

type modSpec struct {
	modFile string // path to the go.mod file (go.dev/ref/mod#glos-go-mod-file)
	path    string // module path             (go.dev/ref/mod#glos-module-path)
}
 
// registerModPaths resolves each specified go.work or go.mod file (expanding
// go.work files into their constituent go.mod paths) and sets rg.modules
// to the resulting list of modSpec values.
func (rg *reportGenerator) registerModPaths(modFiles string) error {
	var modules []modSpec
	for _, file := range splitModFiles(modFiles) {
		paths, err := rg.goModPaths(file)
		if err != nil { return err }
		for _, path := range paths {
			modPath, err := rg.readModPath(path)
			if err != nil { return err }
			modules = append(modules, modSpec{path: modPath, modFile: path})
		}
	}

	if len(modules) == 0 {
		return fmt.Errorf("cannot resolve %q", modFiles)
	}

	rg.modules = modules
	return nil
}

// filterModPaths removes modules from rg.modules that contain no
// coverage entries, which can occur when a go.work file references
// a module with no testable packages (e.g., a doc or tools module).
//
// It returns an error if no profiles exist or if no module has coverage entries.
func (rg *reportGenerator) filterModPaths() error {
	if len(rg.profiles) == 0 {
		return errors.New("no coverage profiles found")
	}

	pkgToMod := rg.assignPkgsToMods(rg.pkgPaths())
	covered  := make(map[int]struct{}, len(pkgToMod))
	for _, idx := range pkgToMod {
		covered[idx] = struct{}{}
	}

	filtered := make([]modSpec, 0, len(rg.modules))
	for i, mod := range rg.modules {
		if _, ok := covered[i]; ok {
			filtered = append(filtered, mod)
		}
	}
	rg.modules = filtered

	if len(rg.modules) == 0 {
		return errors.New("no module has coverage entries")
	}

	return nil
}

// resolveRepoURL determines the repository URL for the Go module
// by reading the git remote origin and normalizing it to an HTTP(S) URL,
// falling back to the module path if no remote is configured.
func (rg *reportGenerator) resolveRepoURL(ctx context.Context, runner runner) {
	if len(rg.modules) > 1 { return } // repoURL unused in multi-module mode
	cmd      := exec.CommandContext(ctx, "git", "config", "--get", "remote.origin.url")
	cmd.Dir   = filepath.Dir(rg.modules[0].modFile)
	out, err := runner.Output(cmd)
	if err != nil {
		// fallback: module path is a valid URL; vanity URLs resolve via go-import:
		//   - go.dev/ref/mod#vcs-find
		//   - pkg.go.dev/cmd/go#hdr-Fully_qualified_import_paths
		rg.repoURL = "https://" + rg.modules[0].path
		return
	}

	originURL := strings.TrimSpace(string(out))

	var u *url.URL
	if strings.Contains(originURL, "://") {
		u, err  = url.Parse(originURL)
		if err != nil {
			rg.repoURL = "https://" + rg.modules[0].path
			return
		}
		originURL = u.Scheme + "://" + u.Host + u.Path   // preserve port (same protocol)
		if u.Scheme != "http" && u.Scheme != "https" {
			if u.Scheme == "file" || u.Hostname() == "" {
				rg.repoURL = "https://" + rg.modules[0].path
				return
			}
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
			rg.repoURL = "https://" + rg.modules[0].path // local path (e.g., /srv/repos/foo) - not a valid URL
			return
		}
	}

	rg.repoURL = strings.TrimSuffix(strings.TrimSuffix(originURL, "/"), ".git")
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

// readModPath parses the go.mod file at modFile and returns its module path.
//
// It returns an error if the file cannot be read or parsed, or if it
// contains no module directive.
func (rg *reportGenerator) readModPath(modFile string) (string, error) {
	data, err := rg.fsys.ReadFile(modFile)
	if err != nil {
		return "", fmt.Errorf("cannot read %q: %w", modFile, err)
	}

	goMod, err := modfile.Parse(modFile, data, nil)
	if err != nil {
		return "", fmt.Errorf("cannot parse %q: %w", modFile, err)
	}

	if goMod.Module == nil {
		return "", fmt.Errorf("%q contains no module directive", modFile)
	}

	return goMod.Module.Mod.Path, nil
}

// splitModFiles splits the comma-delimited list of user-specified
// go.mod files, trims whitespace from each entry, drops empty
// entries, and returns the cleaned paths.
func splitModFiles(s string) []string {
	parts := strings.Split(s, ",")
	files := make([]string, 0, len(parts))
	for _, f := range parts {
		f = strings.TrimSpace(f)
		if f == "" { continue }
		files = append(files, filepath.Clean(f))
	}
	return files
}
