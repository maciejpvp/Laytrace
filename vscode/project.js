const { spawn } = require('node:child_process');
const fs = require('node:fs/promises');
const path = require('node:path');
const readline = require('node:readline');

const markers = new Map([
  ['pulumi', ['Pulumi.yaml', 'Pulumi.yml']],
  ['aws-cdk', ['cdk.json']],
]);

async function fileInfo(file, inspect = fs.stat) {
  try {
    return await inspect(file);
  } catch (error) {
    if (error.code !== 'ENOENT') throw error;
  }
}

async function providersAt(folder) {
  const providers = [];
  for (const [provider, files] of markers) {
    for (const file of files) {
      if ((await fileInfo(path.join(folder, file)))?.isFile()) {
        providers.push(provider);
        break;
      }
    }
  }
  return providers;
}

async function defaultProject(root, activeFile) {
  if (!root || !activeFile) return root;
  let folder = path.dirname(activeFile);
  let relative = path.relative(root, folder);
  while (relative && relative !== '..' && !relative.startsWith('..' + path.sep) && !path.isAbsolute(relative)) {
    if ((await providersAt(folder)).length) return folder;
    folder = path.dirname(folder);
    relative = path.relative(root, folder);
  }
  return root;
}

function projectBlocker({ local, hasWorkspace, trusted, folder, detected, provider }) {
  if (!local) return 'Open your project in a local VS Code window to generate a report.';
  if (!hasWorkspace) return 'Open the folder that contains your infrastructure project.';
  if (!trusted) return 'Trust this workspace to run the infrastructure preview.';
  if (!folder) return 'Choose your infrastructure project folder.';
  if (!detected.length) return 'No Pulumi.yaml, Pulumi.yml, or cdk.json found. Choose the folder that contains one of these files.';
  if (!detected.includes(provider)) return 'Both Pulumi and AWS CDK were found. Choose which project to preview.';
  return '';
}

async function previewInvocation(folder, provider, costs, trusted) {
  if (!trusted) throw new Error('Trust this workspace to generate a report.');
  if (!folder) throw new Error('Choose an IaC project folder.');
  if (!markers.has(provider)) throw new Error('Choose a provider.');
  if (!(await providersAt(folder)).includes(provider)) {
    throw new Error(`The project folder must contain ${markers.get(provider).join(' or ')}.`);
  }

  const args = ['preview', `--provider=${provider}`, '--no-open'];
  if (costs) {
    args.push('--costs');
    const assumptions = path.join(folder, 'cost-assumptions.json');
    // Let the CLI validate existing inputs, including broken symlinks and directories.
    if (await fileInfo(assumptions, fs.lstat)) args.push('--cost-assumptions', assumptions);
  }
  return { args, report: path.join(folder, 'laytrace.html') };
}

function costPrompt(folder, provider, extensionPath) {
  const skill = path.join(extensionPath, 'skills', 'cost-estimate', 'SKILL.md');
  const executable = bundledCLI(extensionPath);
  return [
    'Prepare workload assumptions for the current working tree for a Laytrace AWS cost estimate.',
    `IaC project directory: ${JSON.stringify(folder)}`,
    `Provider: ${provider}`,
    `Write the assumptions to: ${JSON.stringify(path.join(folder, 'cost-assumptions.json'))}`,
    `Read and follow the Laytrace cost-estimate skill at ${JSON.stringify(skill)} and its linked references.`,
    `Use the bundled Laytrace executable at ${JSON.stringify(executable)} for local graph and query operations (pass it via --cli to the skill helper).`,
    'Use trusted local snapshots and repository evidence. If a matching snapshot is unavailable, trace the local code and record the coverage gap.',
    'Cite evidence for material quantities, ask about missing inputs, and record unknowns. Do not call AWS, fetch prices, or request credentials.',
  ].join('\n');
}

function bundledCLI(extensionPath) {
  const platform = `${process.platform}-${process.arch}`;
  const executable = process.platform === 'win32' ? 'laytrace.exe' : 'laytrace';
  return path.join(extensionPath, 'bin', platform, executable);
}

function runPreview(executable, args, cwd, output, onProgress = () => {}) {
  return new Promise((resolve, reject) => {
    const child = spawn(executable, args, { cwd, windowsHide: true, stdio: ['ignore', 'pipe', 'pipe'] });
    let diagnostic = '';
    child.stdout.setEncoding('utf8').on('data', text => output.append(text));
    child.stderr.setEncoding('utf8').on('data', text => output.append(text));
    const lines = readline.createInterface({ input: child.stderr, crlfDelay: Infinity });
    lines.on('line', line => {
      if (/^\[[1-9]\d*\/[1-9]\d*\] \S/.test(line)) onProgress(line);
      if (line.startsWith('laytrace: ')) diagnostic = line.slice('laytrace: '.length).trim();
    });
    child.on('error', error => reject(new Error(
      `Unable to start the bundled Laytrace CLI (${error.code}). Reinstall the extension for a supported desktop platform.`,
    )));
    child.on('close', (code, signal) => {
      if (code === 0) return resolve();
      reject(new Error(diagnostic
        || `Laytrace preview failed (${signal || `exit ${code}`}). Check the Laytrace output for details.`));
    });
  });
}

module.exports = { bundledCLI, costPrompt, defaultProject, previewInvocation, projectBlocker, providersAt, runPreview };
