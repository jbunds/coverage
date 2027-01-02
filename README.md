[![Go Version](https://img.shields.io/github/go-mod/go-version/jbunds/coverage?logo=go)](https://github.com/jbunds/coverage/blob/main/go.mod)
[![SCC LoC](https://sloc.xyz/github/jbunds/coverage/?category=code&lower=true&badge-bg-color=darkslategrey)](https://github.com/jbunds/coverage/blob/main/doc/code_stats.md)
[![pre-commit](https://img.shields.io/badge/pre--commit-enabled-brightgreen?logo=pre-commit)](https://github.com/pre-commit/pre-commit)
[![tests](https://github.com/jbunds/coverage/actions/workflows/test-go.yml/badge.svg)](https://github.com/jbunds/coverage/actions/workflows/test-go.yml)
[![coverage](https://img.shields.io/endpoint?url=https://gist.githubusercontent.com/jbunds/5a36403860174baeee62844ab96a77d9/raw/coverage.json)](https://github.com/jbunds/coverage/actions/workflows/test-go.yml)
[![lint](https://github.com/jbunds/coverage/actions/workflows/lint-go.yml/badge.svg)](https://github.com/jbunds/coverage/actions/workflows/lint-go.yml)
[![linted with Biome](https://img.shields.io/badge/linted_with-Biome-lightseagreen?style=flat&logo=biome)](https://biomejs.dev)

[simple-tree]:      https://github.com/psnet/simple-tree
[k8s]:              https://github.com/kubernetes/kubernetes
[light theme]:      ./screenshots/light_theme.jpg "light theme"
[dark theme]:       ./screenshots/dark_theme.jpg   "dark theme"
[action]:           https://github.com/jbunds/coverage/blob/main/action.yml
[workflow]:         https://github.com/jbunds/coverage/blob/main/.github/workflows/pages.yml
[actions]:          https://docs.github.com/actions
[workflows]:        https://docs.github.com/actions/concepts/workflows-and-actions/workflows
[pages]:            https://docs.github.com/pages

#### Simple Web UI for Go Test Coverage

Drop-in replacement for `go tool cover -html`.

The `coverage` Go module renders an HTML file for each `*.go` source file
listed in the specified Go test coverage profile file (typically created
per an invocation of `go test -coverprofile`).

The program expects the specification of two flags with corresponding
arguments (see [usage](#cli-usage) below):

```sh
-coverprofile  # path to the coverage profile file
-outdir        # path where HTML files will be written
```

The generated HTML files are marked up to identify which statements are
covered by tests (green), and which statements are not (red). Each HTML
file is written to the specified path (per the `-outdir` flag) following
the same directory structure as the source from which the coverage profile
file (per the `-coverprofile` flag) was created.

The program then renders an `index.html` file to the specified path which
provides a navigable view of the source rendered as a directory tree on the
left, where each node is either a subdirectory (`📁 <subdirectory>`) or a
source file (`<source file>.go`). Clicking on a subdirectory node expands
its contents, and clicking on a source file node renders the marked up
source in a child iframe positioned to the right of the directory tree.

The rendered HTML files can be viewed in a browser, either directly via
the `file://` scheme, or via an HTTP server using the `http://` scheme.

With JavaScript enabled in the browser, buttons are available to:

- ![tree](doc/tree.svg)     &nbsp;toggle between showing or hiding the source tree pane
- ![expand](doc/expand.svg) &nbsp;toggle between a fully-collapsed and fully-expanded source tree
- ![lines](doc/lines.svg)   &nbsp;toggle between showing or hiding a column of line numbers along the left side of the source code
- ![funcs](doc/funcs.svg)   &nbsp;toggle between showing or hiding the bodies of all top-level functions and methods in the source code
- ![theme](doc/theme.svg)   &nbsp;toggle between **light** and **dark** themes

See also [![DeepWiki](doc/deepwiki.svg)](https://deepwiki.com/jbunds/coverage)
and [![Go Reference](https://pkg.go.dev/badge/github.com/jbunds/coverage.svg)](https://pkg.go.dev/github.com/jbunds/coverage)

---

#### User Interface

[demo.mp4](https://github.com/user-attachments/assets/779e1070-cd20-4ddc-a793-5b1114480cc0)

**light** theme:

![light theme][light theme]

**dark** theme:

![dark theme][dark theme]

The well-known and relatively large (\~4.0M LoC, \~13,600 Go files, \~3,250
packages) [Kubernetes][k8s] project was chosen for the demo to illustrate
the features and performance.

---

#### CLI Usage

```sh
$ go install github.com/jbunds/coverage@latest

$ go run github.com/jbunds/coverage -h
coverage usage:

  -coverprofile string
    	path to the coverage profile file
  -gomod string
    	path to a go.work file or a comma-delimited list of go.mod paths (default "go.mod")
  -n	suppress opening the browser (overrides -s)
  -order value
    	per-file coverage stdout rows sort order (default "lex")
  -outdir string
    	path where HTML files will be written
  -s	serve the generated HTML via an HTTP server
  -tags string
    	comma-delimited list of build tags active when the coverage profile was generated
```

---

#### GitHub Workflow Configuration

Aside from the [CLI interface](#cli-usage) outlined above, there are two ways
to incorporate the `coverage` module within [GitHub workflows][workflows]:

1. The [`jbunds/coverage@v1`][action] reusable [GitHub Action][actions] runs
   `go test` with coverage, enforces a coverage threshold, and generates the
   test coverage HTML report in `coverage-report-outdir`. For example:

   ```yaml
   - uses: jbunds/coverage@v1
     id:   coverage_report
     with:
       go-mod:                 'go.mod'            # optional; default is 'go.mod'
       test-args:              '-race -timeout=5m' # optional; default is ''      (space-delimited)
       test-pkgs:              './...'             # optional; default is './...' (space-delimited)
       cover-pkg:              './...'             # optional; default is './...' (space-delimited)
       workspace-repos:        'user/project'      # optional; default is ''      (space-delimited)
       coverage-threshold:     '50'                # optional; default is '0'
       coverage-report-outdir: 'coverage_report'   # optional; default is 'coverage_report'
   ```

   All parameters are optional.

   The action publishes two outputs, `coverage-percent` (aggregate coverage
   percentage) and `coverage-profile` (coverage profile file) accessible
   downstream via:

   ```yaml
   ${{ steps.coverage_report.outputs.coverage-percent }}
   ${{ steps.coverage_report.outputs.coverage-profile }}
   ```

   See [`jbunds/progress/.github/workflows/test-go.yml`](https://github.com/jbunds/progress/blob/main/.github/workflows/test-go.yml#:~:text=jbunds/coverage)
   for a working example.

2. The [`jbunds/coverage/.github/workflows/pages.yml@v1`][workflow] reusable
   [GitHub Workflow][workflows] generates the test coverage report and deploys
   it to [GitHub Pages][pages]. For example:

   ```yaml
   jobs:
     pages:
       permissions:
         contents: read
         pages:    write
         id-token: write
       uses: jbunds/coverage/.github/workflows/pages.yml@v1
       with:
         go-mod:                 'go.mod'            # optional; default is 'go.mod'
         test-args:              '-race -timeout=5m' # optional; default is ''      (space-delimited)
         test-pkgs:              './...'             # optional; default is './...' (space-delimited)
         cover-pkg:              './...'             # optional; default is './...' (space-delimited)
         workspace-repos:        'user/project'      # optional; default is ''      (space-delimited)
         coverage-threshold:     '50'                # optional; default is '0'
         coverage-report-outdir: 'coverage_report'   # optional; default is 'coverage_report'
   ```

   See [`jbunds/progress/.github/workflows/pages.yml`](https://github.com/jbunds/progress/blob/main/.github/workflows/pages.yml#:~:text=jbunds/coverage)
   for a working example.

   See [jbunds.github.io/coverage/](https://jbunds.github.io/coverage/)
   (multi-module) or
   [jbunds.github.io/progress/](https://jbunds.github.io/progress/)
   (single-module) for example HTML reports uploaded to Pages.

---

### CI environment variables

When `GITHUB_ACTIONS` is set to `true`, the tool reads the following
environment variables to enable coverage delta reporting against a
prior successful run:

| Variable                   | Purpose                                                           |
| :------------------------- | :---------------------------------------------------------------- |
| `COVERAGE_BASELINE`        | Path to a previously generated coverage profile file              |
| `COVERAGE_BASELINE_SHASUM` | Git SHA hash sum of the prior run (displayed in the delta header) |
| `COVERAGE_BASELINE_BRANCH` | Branch of the prior run (displayed in the delta header)           |

These are set by the CI workflow via `GITHUB_ENV` after downloading the prior
run's coverage artifact. They are intentionally not exposed as CLI flags:
the values are only meaningful in a CI context, and routing them through
the environment keeps the API surface minimal.

If `COVERAGE_BASELINE` is set but the file does not exist (e.g., the artifact
download failed), the tool falls back to a simple table with no delta.

---

### Child HTTP server mode

When file descriptor 3 is an inherited socket, the tool skips report generation
and serves the `-outdir` directory over HTTP indefinitely. The child process is
reparented to PID 1 when the parent exits, and can be terminated via its PID.

This mode is used internally by the `-s` flag to keep the parent process
free to handle OS signals while the server runs as a child process.

---

#### But _Why?_

The motivation behind the `coverage` module is to provide a richer UI than
that produced by `go tool cover -html`, with minimal JavaScript
([81 lines](https://github.com/jbunds/coverage/tree/main/assets/js) in total,
most of which is either trivial button event-listener boilerplate used to
toggle CSS selectors, or theme and line numbers user preference persistence).

[`r`'s opinion](https://go.dev/issue/25368#issuecomment-393720254)

##### Prior Art

The CSS code ([342 lines](https://github.com/jbunds/coverage/tree/main/assets/css)
in total) was inspired by and adapted from [psnet/simple-tree][simple-tree],
and it could probably benefit from further refinement.
But I am not a CSS expert, and it fulfills the required behavior as-is.

[chmouel/go-better-html-coverage](https://github.com/chmouel/go-better-html-coverage)
is similar but provides a much richer UI afforded by its extensive use of
JavaScript. I couldn't get it to work with the [Kubernetes][k8s] codebase.
