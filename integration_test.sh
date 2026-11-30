#!/usr/bin/env bash

# workflow required when modifying non-test *.go files
#
# the changes to the testdata files should be reviewed before committing

tmpdir=$(mktemp -d) || exit 1
trap 'rm -rf $tmpdir' EXIT

for skip in '-skip TestIntegrationTest|TestClassifierMatchesTreeSitter' ''; do  #fuglyButFunctional
  go test -race -coverprofile $tmpdir/cov.out $skip
  awk 'NR==1 { print; next } { if ($NF > 0) $NF = 1; print }' $tmpdir/cov.out > testdata/cov.out  # normalize hit counts
  go run . -coverprofile testdata/cov.out -outdir $tmpdir -n
  cp $tmpdir/github.com/jbunds/coverage/*.go.html testdata
done
