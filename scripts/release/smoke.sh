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
"$binary" render --offline --provider=pulumi --input "$fixture" --output offline.html
grep -Fq 'atob(' offline.html
if grep -Fq 'https://cdn.jsdelivr.net' offline.html; then
  echo 'Offline report references the CDN' >&2
  exit 1
fi
if [[ $version == *-dev.* ]]; then
  # Minimal Linux images ship sha256sum but may omit cmp.
  report_hash=$(sha256sum < report.html)
  offline_hash=$(sha256sum < offline.html)
  if [[ $report_hash == "$offline_hash" ]]; then
    exit 0
  fi
fi
grep -Fq 'https://cdn.jsdelivr.net/gh/maciejpvp/Laytrace@' report.html
test "$(wc -c < report.html)" -lt "$(wc -c < offline.html)"
