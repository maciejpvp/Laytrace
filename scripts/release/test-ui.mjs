import assert from 'node:assert/strict';
import { execFile } from 'node:child_process';
import { mkdir, mkdtemp, readFile, rm, symlink, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { promisify } from 'node:util';

const exec = promisify(execFile);
const { chromium, _electron } = await import(process.env.LAYTRACE_PLAYWRIGHT ?? 'playwright-core');
const [target, input, vscodeCLI, vscodeExecutable] = process.argv.slice(2);
const timeout = 20_000;

if (target === 'viewer') {
  const browser = await chromium.launch({ executablePath: process.env.LAYTRACE_CHROMIUM });
  try {
    const report = await browser.newPage({ viewport: { width: 1440, height: 900 } });
    report.setDefaultTimeout(timeout);
    await report.goto(pathToFileURL(path.resolve(input)).href);
    await report.getByPlaceholder('Search resources…').fill('Queue');
    await report.locator('button[data-resource]').filter({ hasText: 'Queue' }).first().click();
    const inspector = report.locator('#inspector');
    await inspector.getByRole('button', { name: 'Show dependents' }).click();
    await inspector.getByText('After changes', { exact: true }).waitFor();
    await inspector.getByText('1 dependent resource', { exact: true }).waitFor();
    await report.getByRole('button', { name: /Topic, AWS::SNS::Topic, dependent resource/ }).waitFor();
    assert.equal(await inspector.getByRole('combobox', { name: 'Dependent resources snapshot' }).count(), 0);
    console.log('Viewer showed the CDK replacement’s target-state dependent.');
  } finally {
    await browser.close();
  }
} else if (target === 'vscode') {
  const sandbox = await mkdtemp(path.join(tmpdir(), 'laytrace-vsix-'));
  const workspace = path.join(sandbox, 'repo');
  const profile = path.join(sandbox, 'profile');
  const extensions = path.join(sandbox, 'extensions');
  const terraform = path.join(workspace, 'terraform');
  const rules = path.join(workspace, 'change rules.json');
  try {
    await mkdir(path.join(terraform, 'child'), { recursive: true });
    await mkdir(path.join(profile, 'User'), { recursive: true });
    await writeFile(path.join(workspace, 'cdk.json'), '{}');
    await writeFile(path.join(terraform, 'modules.hcl'), 'module "child" { source = "./child" }\n');
    await symlink('modules.hcl', path.join(terraform, 'main.tf'));
    await writeFile(path.join(terraform, 'child', 'main.tf'), 'resource "terraform_data" "selected" { input = "preview" }\n');
    await writeFile(rules, JSON.stringify([
      { id: 'preview-input', message: 'Preview input selected', resourceType: 'terraform_data', path: ['input'], becomes: 'preview' },
    ]));
    await writeFile(path.join(profile, 'User', 'settings.json'), JSON.stringify({
      'security.workspace.trust.enabled': false,
      'workbench.startupEditor': 'none',
      'workbench.tips.enabled': false,
      'telemetry.telemetryLevel': 'off',
      'update.mode': 'none',
    }));
    await exec('terraform', ['init', '-input=false', '-no-color'], { cwd: terraform, timeout });
    const isolated = ['--user-data-dir', profile, '--extensions-dir', extensions];
    await exec(vscodeCLI, [...isolated, '--install-extension', path.resolve(input), '--force'], { timeout: 60_000 });
    const app = await _electron.launch({
      executablePath: vscodeExecutable,
      args: [...isolated, '--skip-welcome', '--skip-release-notes', '--new-window', workspace],
      timeout: 60_000,
      env: { ...process.env, CHECKPOINT_DISABLE: '1' },
    });
    try {
      const window = await app.firstWindow();
      window.setDefaultTimeout(timeout);
      await window.locator('.monaco-workbench').waitFor();
      await window.locator('.statusbar-item').filter({ hasText: /Laytrace/ }).click();
      const panel = window.frameLocator('iframe.webview').frameLocator('#active-frame');
      await panel.getByRole('button', { name: 'Scan', exact: true }).click();
      const root = panel.getByRole('checkbox', { name: /repo.*AWS CDK/ });
      const selected = panel.getByRole('checkbox', { name: /terraform.*Terraform/ });
      await root.waitFor();
      await selected.waitFor();
      const rulesField = panel.getByRole('textbox', { name: 'Change rules file' });
      await root.check();
      await panel.locator('#generate:enabled').waitFor();
      await rulesField.waitFor();
      await root.uncheck();
      assert.equal(await panel.getByRole('checkbox', { name: /child.*Terraform/ }).count(), 0);
      const generate = panel.getByRole('button', { name: 'Generate report' });
      await panel.locator('#generate:disabled').waitFor();
      await rulesField.waitFor({ state: 'hidden' });
      await selected.check();
      assert.equal(await root.isChecked(), false);
      await rulesField.waitFor();
      await app.evaluate(({ dialog }, selectedPath) => {
        const showOpenDialog = dialog.showOpenDialog;
        dialog.showOpenDialog = async (...args) => {
          if (args.at(-1)?.filters?.some(({ extensions }) => extensions.includes('json'))) {
            return { canceled: false, filePaths: [selectedPath] };
          }
          return showOpenDialog(...args);
        };
      }, rules);
      await panel.getByRole('button', { name: 'Choose JSON file…' }).click();
      await panel.getByRole('button', { name: 'Change JSON file…' }).waitFor();
      assert.equal(await rulesField.inputValue(), rules);
      await generate.click();
      await window.getByRole('tab', { name: /Laytrace Report/ }).waitFor();
      const html = await readFile(path.join(workspace, 'laytrace.html'), 'utf8');
      const graph = JSON.parse(html.match(/<script [^>]*id="laytrace-data"[^>]*>(.*?)<\/script>/s)?.[1]);
      assert.equal(graph.previewProvider, 'terraform');
      const resource = graph.nodes.find(node => node.type === 'terraform_data' && node.name === 'selected');
      assert.deepEqual(resource?.changeRuleMatches, ['preview-input']);
      const report = window.frameLocator('iframe.webview:visible').frameLocator('#active-frame');
      await report.getByRole('button', { name: /Resource changes.*1 flagged/ }).click();
      await report.getByRole('button', { name: 'Rule filter: All changes' }).click();
      await report.getByRole('menuitemradio', { name: /Preview input selected/ }).click();
      const changes = report.getByRole('region', { name: 'Resource changes' });
      await changes.getByText('Showing 1 resource', { exact: true }).waitFor();
      await changes.locator('button[data-change-resource]').filter({ hasText: 'selected' }).click();
      await report.locator('#inspector').getByText('Preview input selected', { exact: true }).waitFor();
      console.log('Installed VSIX selected a rules file, filtered the report, and showed the rule in the resource inspector.');
    } finally {
      await app.close();
    }
  } finally {
    await rm(sandbox, { recursive: true, force: true });
  }
} else {
  throw new Error('Usage: test-ui.mjs viewer REPORT.html | vscode PACKAGE.vsix CODE_CLI CODE_EXECUTABLE');
}
