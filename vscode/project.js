const fs = require('node:fs/promises');
const path = require('node:path');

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

module.exports = { bundledCLI, costPrompt, defaultProject, previewInvocation, providersAt };
