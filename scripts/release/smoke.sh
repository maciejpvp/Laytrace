#!/usr/bin/env bash
set -euo pipefail

version=$1
fixture=$(realpath "$2")
binary=${3:-laytrace}
if [[ $binary == */* ]]; then binary=$(realpath "$binary"); fi
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cd "$work"
"$binary" --version | grep -F "laytrace $version (commit "
"$binary" --help | grep -F 'render'
"$binary" render --provider=pulumi --input "$fixture" --output report.html
grep -Fq 'id="laytrace-data"' report.html
grep -Fq 'id="laytrace-licenses"' report.html
grep -Fq 'AWS::' report.html || grep -Fq 'aws:' report.html
test "$(wc -c < report.html)" -gt 100000
