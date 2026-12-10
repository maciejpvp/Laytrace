const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const { writeFileSync } = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const test = require('node:test');
const {
  bundledCLI, costPrompt, defaultProject, previewInvocation, projectBlocker, providersAt,
  pulumiStacks, runPreview, scanProjects,
} = require('./project');

async function workspace(t) {
  const root = await fs.mkdtemp(path.join(os.tmpdir(), 'laytrace test #'));
  t.after(() => fs.rm(root, { recursive: true, force: true }));
  return root;
}

test('finds the closest project within the active workspace folder', async t => {
  const root = await workspace(t);
  const project = path.join(root, 'infra');
  const src = path.join(project, 'src');
  await fs.mkdir(src, { recursive: true });
  await fs.writeFile(path.join(root, 'cdk.json'), '{}');
  await fs.writeFile(path.join(project, 'Pulumi.yml'), 'name: infra\n');

  assert.equal(await defaultProject(root, path.join(src, 'index.ts')), project);
  assert.equal(await defaultProject(root, path.join(root, 'README.md')), root);
  assert.equal(await defaultProject(root, path.join(root, '..', 'other', 'index.ts')), root);
  assert.equal(await defaultProject(root, undefined), root);
  assert.deepEqual(await providersAt(root), ['aws-cdk']);
  assert.deepEqual(await providersAt(project), ['pulumi']);
  assert.deepEqual(await providersAt(src), []);

  await fs.writeFile(path.join(project, 'cdk.json'), '{}');
  await fs.writeFile(path.join(project, 'main.tf'), '');
  assert.deepEqual(await providersAt(project), ['pulumi', 'aws-cdk', 'terraform']);
});

test('explains why report generation is blocked and allows any detected provider', () => {
  const project = {
    local: true, hasWorkspace: true, trusted: true, folder: '/project', detected: ['pulumi', 'aws-cdk', 'terraform'],
  };
  assert.match(projectBlocker({ ...project, local: false }), /local VS Code window/);
  assert.match(projectBlocker({ ...project, hasWorkspace: false, trusted: false }), /Open the folder/);
  assert.match(projectBlocker({ ...project, trusted: false }), /Trust this workspace/);
  assert.match(projectBlocker({ ...project, folder: '' }), /Choose your infrastructure/);
  assert.match(projectBlocker({ ...project, detected: [] }), /Scan this folder/);
  assert.match(projectBlocker(project), /Multiple infrastructure providers/);
  assert.equal(projectBlocker({ ...project, provider: 'pulumi' }), '');
  assert.equal(projectBlocker({ ...project, provider: 'aws-cdk' }), '');
  assert.equal(projectBlocker({ ...project, provider: 'terraform' }), '');
});

test('streams complete preview stages and keeps the final CLI diagnostic', async t => {
  const root = await workspace(t);
  let log = '';
  const output = { append: text => { log += text; } };
  const stages = [];
  const script = `
    const fs = require('node:fs');
    process.stdout.write('[1/1] Not a progress line\\n');
    process.stderr.write('[1/3] Checking project\\r\\n[2/');
    setTimeout(() => {
      process.stderr.write('3] Running CDK diff\\nlay');
      const deadline = Date.now() + 2000;
      const wait = setInterval(() => {
        if (fs.existsSync('progress-seen')) {
          clearInterval(wait);
          process.stderr.write('trace: Install the CDK CLI.\\n', () => { process.exitCode = 1; });
        } else if (Date.now() > deadline) {
          clearInterval(wait);
          process.exitCode = 2;
        }
      }, 10);
    }, 20);
  `;
  await assert.rejects(runPreview(process.execPath, ['-e', script], root, output, step => {
    stages.push(step);
    if (step.startsWith('[2/')) writeFileSync(path.join(root, 'progress-seen'), '');
  }), {
    message: 'Install the CDK CLI.',
  });
  assert.deepEqual(stages, ['[1/3] Checking project', '[2/3] Running CDK diff']);
  assert.ok(log.includes('[1/1] Not a progress line\n'));
  assert.ok(log.includes('laytrace: Install the CDK CLI.\n'));
  await assert.rejects(runPreview(process.execPath, ['-e', 'process.exitCode = 2'], root, output), /exit 2/);
  await assert.rejects(runPreview(path.join(root, 'missing'), [], root, output), /Unable to start/);
});

test('builds preview arguments and sends existing assumptions to the CLI for validation', async t => {
  const root = await workspace(t);
  const assumptions = path.join(root, 'cost-assumptions.json');
  await fs.writeFile(path.join(root, 'Pulumi.yaml'), 'name: infra\n');
  const plain = ['preview', '--provider=pulumi', '--no-open'];
  const withCosts = [...plain, '--costs'];

  assert.deepEqual(await previewInvocation(root, 'pulumi', false, true), {
    args: plain, report: path.join(root, 'laytrace.html'),
  });
  assert.deepEqual((await previewInvocation(root, 'pulumi', true, true)).args, withCosts);
  await fs.writeFile(assumptions, '{invalid JSON');
  assert.deepEqual((await previewInvocation(root, 'pulumi', true, true)).args, [...withCosts, '--cost-assumptions', assumptions]);
  assert.deepEqual((await previewInvocation(root, 'pulumi', false, true)).args, plain);
  await assert.rejects(previewInvocation(root, 'aws-cdk', false, true), /cdk\.json/);
  await assert.rejects(previewInvocation(root, '', false, true), /Choose a provider/);
  await assert.rejects(previewInvocation(root, 'pulumi', true, false), /Trust this workspace/);
  await fs.writeFile(path.join(root, 'cdk.json'), '{}');
  assert.deepEqual((await previewInvocation(root, 'aws-cdk', false, true)).args, ['preview', '--provider=aws-cdk', '--no-open']);
});

test('recognizes Terraform project files and builds optional AWS cost arguments', async t => {
  const root = await workspace(t);
  const project = path.join(root, 'infra');
  await fs.mkdir(path.join(project, 'directory.tf'), { recursive: true });
  await fs.writeFile(path.join(project, '.hidden.tf'), '');
  await fs.writeFile(path.join(project, 'terraform.tfvars'), '');
  await fs.writeFile(path.join(project, 'cost-assumptions.json'), '{}');
  assert.deepEqual(await providersAt(project), []);
  await assert.rejects(previewInvocation(project, 'terraform', false, true), /\.tf or \.tf\.json/);

  const config = path.join(project, 'main.tf.json');
  await fs.writeFile(config, '{}');
  assert.deepEqual(await providersAt(project), ['terraform']);
  assert.equal(await defaultProject(root, config), project);
  assert.deepEqual(await previewInvocation(project, 'terraform', false, true), {
    args: ['preview', '--provider=terraform', '--no-open'],
    report: path.join(project, 'laytrace.html'),
  });
  assert.deepEqual((await previewInvocation(project, 'terraform', true, true)).args, [
    'preview', '--provider=terraform', '--no-open', '--costs', '--cost-assumptions',
    path.join(project, 'cost-assumptions.json'),
  ]);
});

test('passes the chosen rules file for every preview provider', async t => {
  const root = await fs.realpath(await workspace(t));
  const terraform = path.join(root, 'terraform');
  const cdk = { provider: 'aws-cdk', directory: root, included: true };
  await fs.mkdir(terraform);
  await fs.writeFile(path.join(terraform, 'main.tf'), '');
  await fs.writeFile(path.join(root, 'cdk.json'), '{}');
  await fs.writeFile(path.join(root, 'Pulumi.yaml'), 'name: sample');
  const rules = path.join(root, 'review rules #1.json');
  await fs.writeFile(rules, '{invalid JSON');

  assert.deepEqual((await previewInvocation(terraform, 'terraform', true, true, [], rules)).args, [
    'preview', '--provider=terraform', '--no-open', '--costs', '--change-rules', rules,
  ]);
  const target = { provider: 'terraform', directory: terraform, included: true };
  assert.deepEqual((await previewInvocation(root, '', false, true, [cdk, target], rules)).args, [
    'preview', '--no-open', '--target', `aws-cdk=${root}`, '--target', `terraform=${terraform}`, '--change-rules', rules,
  ]);
  assert.deepEqual((await previewInvocation(root, 'terraform', false, true, [cdk, { ...target, included: false }], rules)).args, [
    'preview', '--no-open', '--target', `aws-cdk=${root}`, '--change-rules', rules,
  ]);
  assert.deepEqual((await previewInvocation(root, 'aws-cdk', false, true, [], rules)).args, [
    'preview', '--provider=aws-cdk', '--no-open', '--change-rules', rules,
  ]);
  assert.deepEqual((await previewInvocation(root, 'pulumi', false, true, [], rules)).args, [
    'preview', '--provider=pulumi', '--no-open', '--change-rules', rules,
  ]);
  const pulumi = { provider: 'pulumi', directory: root, stack: 'example/sample/dev', included: true };
  assert.deepEqual((await previewInvocation(root, '', false, true, [pulumi], rules)).args, [
    'preview', '--no-open', '--project', `example/sample/dev=${root}`, '--change-rules', rules,
  ]);
});

test('scans a root project alongside nested projects and previews only the checked targets', async t => {
  const root = await fs.realpath(await workspace(t));
  const base = path.join(root, 'infra', 'base');
  const cdk = path.join(root, 'infra', 'nested', 'analytics project');
  const skipped = path.join(root, 'infra', 'node_modules', 'example');
  for (const file of [
    path.join(base, 'Pulumi.yaml'), path.join(base, 'Pulumi.yml'), path.join(cdk, 'cdk.json'),
    path.join(root, 'main.tf.json'), path.join(root, 'network.tf'), path.join(skipped, 'Pulumi.yaml'),
  ]) {
    await fs.mkdir(path.dirname(file), { recursive: true });
    await fs.writeFile(file, '{}');
  }
  assert.deepEqual(await scanProjects(root), [
    { provider: 'terraform', directory: root },
    { provider: 'pulumi', directory: base },
    { provider: 'aws-cdk', directory: cdk },
  ]);
  const status = {
    local: true, hasWorkspace: true, trusted: true, folder: root, detected: [], provider: '',
  };
  assert.match(projectBlocker({ ...status, scanComplete: true }), /No infrastructure projects/);
  const targets = [
    { provider: 'pulumi', stack: 'example/base/dev', directory: base, included: true },
    { provider: 'pulumi', stack: 'example/base/staging', directory: base, included: false },
    { provider: 'aws-cdk', directory: cdk, included: true },
    { provider: 'terraform', directory: root, included: true },
  ];
  assert.equal(projectBlocker({ ...status, scanComplete: true, targets }), '');
  assert.match(projectBlocker({ ...status, scanComplete: true, targets: [targets[1]] }), /Select at least one/);
  const detectedRoot = { ...status, detected: await providersAt(root) };
  assert.equal(projectBlocker({ ...detectedRoot, scanComplete: true, targets }), '');
  assert.match(projectBlocker({ ...detectedRoot, provider: 'terraform', scanComplete: true, targets: [targets[1]] }), /Select at least one/);
  const assumptions = path.join(root, 'cost-assumptions.json');
  await fs.writeFile(assumptions, '{}');
  assert.deepEqual(await previewInvocation(root, '', true, true, targets), {
    args: [
      'preview', '--no-open',
      '--project', `example/base/dev=${base}`,
      '--target', `aws-cdk=${cdk}`,
      '--target', `terraform=${root}`,
      '--costs', '--cost-assumptions', assumptions,
    ],
    report: path.join(root, 'laytrace.html'),
  });
  await assert.rejects(previewInvocation(root, '', false, false, targets), /Trust this workspace/);
  await assert.rejects(previewInvocation(root, '', false, true, [
    { provider: 'terraform', directory: path.dirname(root), included: true },
  ]), /within the report folder/);
});

test('detects a project with a symlinked Terraform configuration file', async t => {
  const root = await fs.realpath(await workspace(t));
  await fs.writeFile(path.join(root, 'shared.hcl'), 'terraform {}');
  try {
    await fs.symlink('shared.hcl', path.join(root, 'main.tf'), 'file');
  } catch (error) {
    if (process.platform !== 'win32' || error.code !== 'EPERM') throw error;
    return t.skip('Creating file symlinks requires Windows privileges.');
  }
  assert.deepEqual(await scanProjects(root), [{ provider: 'terraform', directory: root }]);
});

test('lists fully qualified Pulumi stacks for the chosen project', { skip: process.platform === 'win32' }, async t => {
  const root = await fs.realpath(await workspace(t));
  const project = path.join(root, 'infra');
  await fs.mkdir(project);
  const previous = process.env.PATH;
  process.env.PATH = root;
  t.after(() => {
    if (previous === undefined) delete process.env.PATH;
    else process.env.PATH = previous;
  });
  const pulumi = path.join(root, 'pulumi');
  await fs.writeFile(pulumi, `#!/bin/sh
case "$PWD" in */infra) ;; *) exit 7 ;; esac
[ "$*" = "stack ls --json --fully-qualify-stack-names --non-interactive" ] || exit 7
printf '%s' '[{"name":"example/infra/staging"},{"name":"example/infra/dev"},{"name":"dev"}]'
`, { mode: 0o700 });
  assert.deepEqual(await pulumiStacks(project), ['example/infra/dev', 'example/infra/staging']);
  await fs.writeFile(pulumi, '#!/bin/sh\necho CANARY_SECRET >&2\nexit 1\n');
  await assert.rejects(pulumiStacks(project), { message: 'Could not list Pulumi stacks. Check Pulumi login and backend access in this project folder.' });
});

test('copies a project-specific prompt with absolute paths to packaged resources', () => {
  const folder = path.resolve('IaC project');
  const extension = path.resolve('Installed extension');
  const prompt = costPrompt(folder, 'aws-cdk', extension);
  for (const value of [
    JSON.stringify(folder),
    'Provider: aws-cdk',
    JSON.stringify(path.join(folder, 'cost-assumptions.json')),
    JSON.stringify(path.join(extension, 'skills', 'cost-estimate', 'SKILL.md')),
    JSON.stringify(bundledCLI(extension)),
  ]) {
    assert.ok(prompt.includes(value));
  }
});
