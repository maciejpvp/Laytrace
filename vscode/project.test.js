const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const os = require('node:os');
const path = require('node:path');
const test = require('node:test');
const { bundledCLI, costPrompt, defaultProject, previewInvocation, providersAt } = require('./project');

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

  await fs.writeFile(path.join(project, 'cdk.json'), '{}');
  assert.deepEqual(await providersAt(project), ['pulumi', 'aws-cdk']);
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
