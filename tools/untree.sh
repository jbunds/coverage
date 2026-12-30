#!/usr/bin/env bash

# useful for validating doc/structure.md, and dirty workspace checks:
#
#   diff <(tools/untree.sh) <(git ls-tree -r --name-only HEAD | grep -Ev '^\.(?:gitignore|github/|golangci\.yml|pre-commit-config\.yaml)')
#   diff <(tools/untree.sh) <(tools/untree.sh | xargs git ls-files)

set -euo pipefail
export LC_ALL=C.UTF-8
shopt -s extglob

declare -a stack=()

while IFS= read -r line; do
  # extract name (strip up to and including "├── " or "└── ")
  name="${line#*├── }"
  name="${name#*└── }"
  name="${name%%+([[:space:]])}"  # trim trailing whitespace

  # depth = number of │ chars in the prefix before ├ or └
  prefix="${line%%[├└]*}"
  depth=$(( ${#prefix} / 4 ))  # each level is "│   " (4 chars in UTF-8)

  stack=("${stack[@]:0:$depth}")
  stack+=("$name")

  IFS=/
  full_path="${stack[*]}"

  #if git ls-files --error-unmatch -- "$full_path" &>/dev/null; then
  if [[ -f "$full_path" ]]; then
    printf '%s\n' "$full_path"
  fi
done < <(grep -E '^[│├└]' doc/structure.md | sed 's/\xc2\xa0/ /g')
