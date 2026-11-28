#!/usr/bin/env bash
set -euo pipefail

tag=$1
number='(0|[1-9][0-9]*)'
identifier='[0-9A-Za-z-]+'
if [[ ! $tag =~ ^v$number\.$number\.$number(-($identifier)(\.$identifier)*)?$ ]]; then
  echo "::error::Expected vMAJOR.MINOR.PATCH or vMAJOR.MINOR.PATCH-PRERELEASE."
  exit 1
fi
if [[ $tag == *-* ]]; then
  IFS=. read -ra identifiers <<< "${tag#*-}"
  for item in "${identifiers[@]}"; do
    [[ ! $item =~ ^0[0-9]+$ ]] || exit 1
  done
  echo prerelease
else
  echo stable
fi
