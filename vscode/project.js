const { execFile, spawn } = require('node:child_process');
const fs = require('node:fs/promises');
const path = require('node:path');
const readline = require('node:readline');
const { promisify } = require('node:util');

const execFileAsync = promisify(execFile);

const providers = new Map([
  ['pulumi', { markers: ['Pulumi.yaml', 'Pulumi.yml'] }],
  ['aws-cdk', { markers: ['cdk.json'] }],
  ['terraform', {
    matches: name => !name.startsWith('.') && (name.endsWith('.tf') || name.endsWith('.tf.json')),
    requirement: 'a .tf or .tf.json file',
  }],
]);

const supportsCosts = provider => providers.has(provider);
const supportsChangeRules = (provider, targets) => targets.some(target => target.included)
  ? targets.some(target => target.included && target.provider === 'terraform')
  : provider === 'terraform';

async function fileInfo(file, inspect = fs.stat) {
  try {
    return await inspect(file);
  } catch (error) {
    if (error.code !== 'ENOENT') throw error;
  }
}

async function providersAt(folder, entries) {
  const detected = [];
  for (const [provider, { markers, matches }] of providers) {
    const files = entries
      ? entries.filter(({ name }) => matches ? matches(name) : markers.includes(name))
      : markers ?? ((await fileInfo(folder, fs.readdir)) ?? []).filter(matches);
    for (const file of files) {
      const name = typeof file === 'string' ? file : file.name;
      const regular = typeof file === 'string' || file.isSymbolicLink()
        ? (await fileInfo(path.join(folder, name)))?.isFile()
        : file.isFile();
      if (regular) {
        detected.push(provider);
        break;
      }
    }
  }
  return detected;
}

const withinRoot = relative =>
  relative !== '..' && !relative.startsWith('..' + path.sep) && !path.isAbsolute(relative);
const containsFolder = (root, folder) => withinRoot(path.relative(root, folder));

async function scanProjects(root, executable) {
  const excluded = new Set(['.git', '.pulumi', '.terraform', 'node_modules', 'vendor', 'cdk.out']);
  const folders = [root];
  const projects = [];
  while (folders.length) {
    const directory = folders.pop();
    const entries = await fs.readdir(directory, { withFileTypes: true });
    for (const provider of await providersAt(directory, entries)) {
      projects.push({ provider, directory });
    }
    for (const entry of entries) {
      if (entry.isDirectory() && !excluded.has(entry.name)) folders.push(path.join(directory, entry.name));
    }
  }
  const terraform = projects.filter(project => project.provider === 'terraform');
  let visible = projects;
  if (terraform.length > 1) {
    try {
      const { stdout } = await execFileAsync(executable, ['terraform-roots', ...terraform.map(project => project.directory)], {
        cwd: root, windowsHide: true, timeout: 30_000,
      });
      const roots = new Set(JSON.parse(stdout));
      visible = projects.filter(project => project.provider !== 'terraform' || roots.has(project.directory));
    } catch {
      throw new Error('Could not identify Terraform root projects with the bundled Laytrace CLI.');
    }
  }
  return visible.sort((a, b) => a.directory.localeCompare(b.directory) || a.provider.localeCompare(b.provider));
}

const qualifiedStack = /^[^/=\s\x00-\x1f]+\/[^/=\s\x00-\x1f]+\/[^/=\s\x00-\x1f]+$/u;

async function pulumiStacks(folder) {
  let stdout;
  try {
    ({ stdout } = await execFileAsync('pulumi', ['stack', 'ls', '--json', '--fully-qualify-stack-names', '--non-interactive'], {
      cwd: folder, windowsHide: true, timeout: 30_000,
    }));
  } catch (error) {
    if (error.code === 'ENOENT') throw new Error('Pulumi CLI not found on PATH.');
    throw new Error('Could not list Pulumi stacks. Check Pulumi login and backend access in this project folder.');
  }
  let stacks;
  try {
    stacks = JSON.parse(stdout);
    if (!Array.isArray(stacks) || stacks.some(stack => typeof stack?.name !== 'string')) throw new Error();
  } catch {
    throw new Error('Pulumi returned an invalid stack list.');
  }
  const names = stacks.map(stack => stack.name).filter(name => qualifiedStack.test(name));
  if (!names.length) throw new Error('No Pulumi stacks with an organization, project, and stack name were found in this project.');
  return [...new Set(names)].sort();
}

async function defaultProject(root, activeFile) {
  if (!root || !activeFile) return root;
  for (let folder = path.dirname(activeFile); ; folder = path.dirname(folder)) {
    const relative = path.relative(root, folder);
    if (!relative || !withinRoot(relative)) return root;
    if ((await providersAt(folder)).length) return folder;
  }
}

function projectBlocker({ local, hasWorkspace, trusted, folder, detected, provider, scanComplete, targets = [] }) {
  if (!local) return 'Open your project in a local VS Code window to generate a report.';
  if (!hasWorkspace) return 'Open the folder that contains your infrastructure project.';
  if (!trusted) return 'Trust this workspace to run the infrastructure preview.';
  if (!folder) return 'Choose your infrastructure project folder.';
  if (scanComplete || !detected.length) {
    if (targets.some(target => target.included)) return '';
    if (!scanComplete) return 'Scan this folder to find infrastructure projects in its subfolders.';
    if (targets.some(target => !target.problem)) return 'Select at least one infrastructure project or stack.';
    return targets.length ? 'No projects are available to preview. Check the scan results.' : 'No infrastructure projects were found.';
  }
  if (!detected.includes(provider)) return 'Multiple infrastructure providers were found. Choose which project to preview.';
  return '';
}

async function previewInvocation(folder, provider, costs, trusted, targets = [], changeRulesPath = '') {
  if (!trusted) throw new Error('Trust this workspace to generate a report.');
  if (!folder) throw new Error('Choose an IaC project folder.');
  const args = ['preview', '--no-open'];
  const selected = targets.filter(target => target.included);
  if (selected.length) {
    const root = await fs.realpath(folder);
    for (const { provider: kind, stack, directory } of selected) {
      const project = await fs.realpath(directory);
      if (!containsFolder(root, project) || !(await providersAt(project)).includes(kind)) {
        throw new Error('Each selected project must have its configuration within the report folder.');
      }
      if (kind === 'pulumi') {
        if (!qualifiedStack.test(stack)) throw new Error('Choose a fully qualified Pulumi stack.');
        args.push('--project', `${stack}=${project}`);
      } else {
        args.push('--target', `${kind}=${project}`);
      }
    }
  } else {
    const config = providers.get(provider);
    if (!config) throw new Error('Choose a provider.');
    if (!(await providersAt(folder)).includes(provider)) {
      const requirement = config.requirement ?? config.markers.join(' or ');
      throw new Error(`The project folder must contain ${requirement}.`);
    }
    args.splice(1, 0, `--provider=${provider}`);
  }

  if (costs && (selected.length || supportsCosts(provider))) {
    args.push('--costs');
    const assumptions = path.join(folder, 'cost-assumptions.json');
    // Let the CLI validate existing inputs, including broken symlinks and directories.
    if (await fileInfo(assumptions, fs.lstat)) args.push('--cost-assumptions', assumptions);
  }
  if (changeRulesPath && supportsChangeRules(provider, targets)) args.push('--change-rules', changeRulesPath);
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

module.exports = {
  bundledCLI, containsFolder, costPrompt, defaultProject, previewInvocation, projectBlocker, providersAt,
  pulumiStacks, runPreview, scanProjects, supportsChangeRules, supportsCosts,
};
