#!/usr/bin/env bash
set -euo pipefail

version=$1
os=$2
arch=$3
assets=$(realpath "$4")
fixture=$(realpath docs/examples/image-pipeline.preview.json)
platform=$os
binary=laytrace
if [[ $os == windows ]]; then platform=win32; binary=laytrace.exe; fi
target_arch=$arch
if [[ $arch == amd64 ]]; then target_arch=x64; fi
target="$platform-$target_arch"
name="laytrace_$version.vsix"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# Compare the packaged executable with the original release archive.
unzip -q "$assets/$name" -d "$work/vsix"
if grep -Fq 'TargetPlatform=' "$work/vsix/extension.vsixmanifest"; then
  echo "Expected a universal VS Code package" >&2
  exit 1
fi
grep -Fq '<Icon>extension/media/icon.png</Icon>' "$work/vsix/extension.vsixmanifest"
if [[ $os == windows ]]; then
  unzip -p "$assets/laytrace_${version}_${os}_$arch.zip" "$binary" > "$work/original"
else
  tar -xOf "$assets/laytrace_${version}_${os}_$arch.tar.gz" "$binary" > "$work/original"
fi
executable="$work/vsix/extension/bin/$target/$binary"
cmp "$work/original" "$executable"
test -s "$work/vsix/extension/skills/cost-estimate/SKILL.md"
test -s "$work/vsix/extension/skills/cost-estimate/references/context.md"
test -s "$work/vsix/extension/skills/cost-estimate/references/assumptions.md"
test -s "$work/vsix/extension/skills/cost-estimate/scripts/context.py"
for resource in viewer.js viewer.css lockup-dark.svg lockup-light.svg icon.png sample.html sample-report.png sample-report-light.png walkthrough-status.png; do
  test -s "$work/vsix/extension/media/$resource"
done
node - "$work/vsix/extension" <<'JS'
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const root = process.argv[2];
const { reportHTML } = require(path.join(root, 'report.js'));
const sample = fs.readFileSync(path.join(root, 'media/sample.html'), 'utf8');
assert.match(reportHTML(sample, {}), /id="laytrace-data"/);
JS
check=(sha256sum -c)
if [[ $os == darwin ]]; then check=(shasum -a 256 -c); fi
(cd "$assets" && awk -v name="$name" '$2 == name' release-manifest.sha256 | "${check[@]}")
bash scripts/release/smoke.sh "$version" "$fixture" "$executable"

if [[ $os == windows ]]; then
  # Windows npm installs cdk.cmd. The bundled CLI should run the package with Node.
  mkdir -p "$work/CDK project/node_modules/"{.bin,aws-cdk/bin}
  printf '{}\n' > "$work/CDK project/cdk.json"
  printf '@exit /b 1\r\n' > "$work/CDK project/node_modules/.bin/cdk.cmd"
  cat > "$work/CDK project/node_modules/aws-cdk/bin/cdk" <<'JS'
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
assert.equal(process.argv[2], 'diff');
const outputFlag = process.argv.indexOf('--output');
assert.ok(outputFlag >= 0);
const out = process.argv[outputFlag + 1];
fs.writeFileSync(path.join(out, 'manifest.json'), JSON.stringify({ artifacts: {
  Example: { type: 'aws:cloudformation:stack', properties: { templateFile: 'Example.template.json' } },
} }));
fs.writeFileSync(path.join(out, 'Example.template.json'), '{"Resources":{"Queue":{"Type":"AWS::SQS::Queue"}}}');
console.log('Stack Example\nResources\n[+] AWS::SQS::Queue Queue');
JS
  (
    cd "$work/CDK project"
    "$executable" preview --provider=aws-cdk --no-open
    grep -Fq 'AWS::SQS::Queue' laytrace.html
    "$executable" preview --provider=aws-cdk --cdk-diff-method=change-set --no-open --output change-set.html
    grep -Fq '"cdkDiffMethod":"change-set"' change-set.html
  )
fi
