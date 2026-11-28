#!/usr/bin/env bash
set -euo pipefail

if [[ $2 == darwin_* && $(uname -s) == Darwin ]]; then
  codesign --force --sign - --timestamp=none "$1"
  codesign --verify --strict "$1"
fi
