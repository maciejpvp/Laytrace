const vscode = acquireVsCodeApi();
const byId = id => document.getElementById(id);
const folder = byId('folder');
const provider = byId('provider');
const costs = byId('costs');
const costOptions = byId('cost-options');
const changeRulesField = byId('change-rules-field');
const changeRules = byId('change-rules');
const chooseChangeRules = byId('choose-change-rules');
const clearChangeRules = byId('clear-change-rules');
const generate = byId('generate');
const choose = byId('choose');
const copy = byId('copy');
const costPrompt = byId('cost-prompt');
const availability = byId('availability');
const providerHelp = byId('provider-help');
const providerField = byId('provider-field');
const scan = byId('scan');
const scanProgress = byId('scan-progress');
const pulumiStacks = byId('pulumi-stacks');
const addStacks = byId('add-stacks');
const stackList = byId('stack-list');
const providerSetup = byId('provider-setup');
const prerequisites = byId('prerequisites');
const openFolder = byId('open-folder');
const manageTrust = byId('manage-trust');
const openReport = byId('open-report');
const output = byId('output');
const status = byId('status');
const error = byId('error');
const projectError = byId('project-error');
const optionsStatus = byId('options-status');
const wizardSample = byId('wizard-sample');
const wizardFeedback = byId('wizard-feedback');
const wizardError = byId('wizard-error');
const navigation = document.querySelectorAll('button[data-view]');
const views = new Map([
  ['welcome', byId('welcome')],
  ['demo', byId('demo')],
  ['project', byId('project')],
]);

const tools = {
  pulumi: 'Install the Pulumi CLI and project dependencies. Log in to your Pulumi backend. Add stacks here or select the active stack in Pulumi. Configure provider credentials for the selected stacks.',
  'aws-cdk': 'Install project dependencies, including the CDK CLI, or make cdk available on PATH. Configure AWS credentials with read access to CloudFormation in the target account and region.',
  terraform: 'Install Terraform on PATH, run terraform init in the project folder, and configure the workspace, variables, and credentials needed by the project.',
};
const providerNames = { pulumi: 'Pulumi', 'aws-cdk': 'AWS CDK', terraform: 'Terraform' };

const applyTheme = () => {
  const light = document.body.matches('.vscode-light, .vscode-high-contrast-light');
  document.documentElement.classList.toggle('dark', !light);
};
new MutationObserver(applyTheme).observe(document.body, { attributes: true, attributeFilter: ['class'] });
applyTheme();

function showView(name, guided = false) {
  const active = views.get(name);
  if (!active) return;
  for (const section of views.values()) section.hidden = section !== active;
  byId('wizard').hidden = name === 'project';
  byId('project-step').hidden = !guided;
  byId('project-back').hidden = !guided;
  byId('toolbar-label').textContent = name === 'project' ? 'Report setup' : 'Getting started';
  active.querySelector('h1').focus();
}

const send = (type, value) => vscode.postMessage({ type, value });
choose.addEventListener('click', () => send('choose'));
byId('sample').addEventListener('click', () => send('sample'));
wizardSample.addEventListener('click', () => send('sample'));
byId('wizard-output').addEventListener('click', () => send('output'));
for (const button of navigation) {
  button.addEventListener('click', () => showView(button.dataset.view, true));
}
openFolder.addEventListener('click', () => send('openFolder'));
manageTrust.addEventListener('click', () => send('manageTrust'));
provider.addEventListener('change', () => send('provider', provider.value));
scan.addEventListener('click', () => send('scan'));
addStacks.addEventListener('click', () => send('addStacks'));
costs.addEventListener('change', () => send('costs', costs.checked));
chooseChangeRules.addEventListener('click', () => send('chooseChangeRules'));
clearChangeRules.addEventListener('click', () => send('clearChangeRules'));
copy.addEventListener('click', () => send('copy'));
openReport.addEventListener('click', () => send('openReport'));
output.addEventListener('click', () => send('output'));
byId('settings').addEventListener('submit', event => {
  event.preventDefault();
  if (!generate.disabled) send('generate');
});

let visibleTargets = '';
function showTargets(targets, disabled) {
  const content = JSON.stringify(targets.map(({ name, location, provider, problem }) => [name, location, provider, problem]));
  if (visibleTargets !== content) {
    visibleTargets = content;
    stackList.replaceChildren(...targets.map(({ name, location, provider, problem }, index) => {
      const item = document.createElement('li');
      const label = document.createElement('label');
      label.className = 'check';
      const checkbox = document.createElement('input');
      checkbox.type = 'checkbox';
      checkbox.addEventListener('change', () => send('includeTarget', { index, checked: checkbox.checked }));
      const text = document.createElement('span');
      text.className = 'stack-label';
      const title = document.createElement('span');
      title.textContent = name;
      const detail = document.createElement('span');
      detail.className = 'field-help';
      detail.textContent = [providerNames[provider], location, problem].filter(Boolean).join(' · ');
      text.append(title, detail);
      label.append(checkbox, text);
      item.append(label);
      return item;
    }));
  }
  stackList.hidden = !targets.length;
  for (const [index, checkbox] of [...stackList.querySelectorAll('input')].entries()) {
    checkbox.checked = Boolean(targets[index].included);
    checkbox.disabled = disabled || Boolean(targets[index].problem);
  }
}

window.addEventListener('message', ({ data }) => {
  if (data.type === 'navigate') return showView(data.view);
  const working = data.busy || data.scanning;
  folder.value = data.folder;
  folder.title = data.folder;
  for (const option of provider.options) {
    option.disabled = !option.value || !data.detected.includes(option.value);
  }
  provider.value = data.provider;
  costs.checked = data.costs && data.supportsCosts;
  choose.textContent = data.folder ? 'Change folder…' : 'Choose folder…';
  choose.disabled = working || !data.local || !data.hasWorkspace;
  scan.hidden = !data.folder;
  scan.disabled = working || !data.trusted || !data.hasWorkspace;
  scan.textContent = data.scanning ? 'Scanning…' : 'Scan';
  scanProgress.hidden = !data.scanning;
  scanProgress.textContent = data.scanning ? 'Finding infrastructure projects and Pulumi stacks…' : '';
  providerField.hidden = data.scanComplete || !data.detected.length;
  provider.disabled = working || data.detected.length < 2;
  const detected = data.detected.length === 1 && !!data.provider;
  provider.dataset.detected = detected && !working;
  providerHelp.textContent = detected ? 'Detected from the project folder.' : '';
  pulumiStacks.hidden = data.scanComplete || data.provider !== 'pulumi';
  addStacks.disabled = working || !data.trusted || !data.hasWorkspace;
  showTargets(data.targets, addStacks.disabled);
  providerSetup.hidden = data.scanComplete || !data.provider;
  prerequisites.textContent = tools[data.provider] || '';
  costOptions.hidden = !!data.provider && !data.supportsCosts;
  changeRulesField.hidden = !data.supportsChangeRules;
  changeRules.value = data.changeRulesPath;
  changeRules.title = data.changeRulesPath;
  chooseChangeRules.textContent = data.changeRulesPath ? 'Change JSON file…' : 'Choose JSON file…';
  chooseChangeRules.disabled = working || !!data.blocker || !data.supportsChangeRules;
  clearChangeRules.hidden = !data.changeRulesPath;
  clearChangeRules.disabled = working;
  costs.disabled = working || !!data.blocker || !data.supportsCosts;
  costPrompt.hidden = data.scanComplete || !costs.checked || !data.provider;
  copy.disabled = costs.disabled;
  generate.disabled = working || !!data.blocker;
  availability.hidden = !data.blocker || working;
  availability.textContent = data.blocker;
  openFolder.hidden = !data.local || data.hasWorkspace || data.busy;
  manageTrust.hidden = !data.local || !data.hasWorkspace || data.trusted || data.busy;
  projectError.textContent = data.feedbackSection === 'project' ? data.message : '';
  optionsStatus.textContent = data.feedbackSection === 'options' ? data.message : '';
  optionsStatus.dataset.error = data.showOutput;
  const outputMessage = data.feedbackSection === 'output' ? data.message : '';
  status.textContent = data.showOutput ? data.failedStep : outputMessage;
  error.textContent = data.showOutput ? outputMessage : '';
  wizardFeedback.hidden = !data.sampleError;
  wizardError.textContent = data.sampleError;
  openReport.hidden = !data.report;
  openReport.disabled = data.busy;
  for (const button of navigation) button.disabled = data.busy;
  byId('sample').disabled = wizardSample.disabled = data.busy;
  output.hidden = !data.busy && !data.showOutput;
});

send('ready');
