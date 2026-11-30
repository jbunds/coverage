#!/usr/bin/env bash

# workflow required when modifying non-test *.go files
#
# the changes to the testdata files should be reviewed before committing
#
# the testdata/ui.go.html golden file may show spurious hit / miss
# coverage inversions between runs due to portInUse in ui.go: whether
# the server port (8000) is in use when the test executes determines
# which conditional branch is exercised (line 110 vs 126), inverting 
# the coverage for the isTerm / openBrowser lines in each

pid=$(lsof -ti tcp:8000 -sTCP:LISTEN)
if [ -n "$pid" ]; then
  printf 'WARNING: PID %s is listening on port 8000\n' $pid
fi

tmpdir=$(mktemp -d) || exit 1
trap 'rm -rf $tmpdir' EXIT

for skip in '-skip TestIntegrationTest|TestClassifierMatchesTreeSitter' ''; do  #fuglyButFunctional
  go test -race -coverprofile cov.out $skip
  go run . -n -gomod go.mod -coverprofile cov.out -outdir $tmpdir
  cp cov.out testdata
  cp $tmpdir/github.com/jbunds/coverage/*.go.html testdata
done
