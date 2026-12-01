const vscode = acquireVsCodeApi();
const byId = id => document.getElementById(id);
const folder = byId('folder');
const provider = byId('provider');
const costs = byId('costs');
const costOptions = byId('cost-options');
const generate = byId('generate');
const choose = byId('choose');
const copy = byId('copy');
const costPrompt = byId('cost-prompt');
const availability = byId('availability');
const providerHelp = byId('provider-help');
const providerSetup = byId('provider-setup');
const prerequisites = byId('prerequisites');
const openFolder = byId('open-folder');
const manageTrust = byId('manage-trust');
const openReport = byId('open-report');
const output = byId('output');
const status = byId('status');
const error = byId('error');
const projectError = byId('project-error');
const costStatus = byId('cost-status');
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
  pulumi: 'Install the Pulumi CLI and project dependencies. Log in to your Pulumi backend, select a stack, and configure its provider credentials.',
  'aws-cdk': 'Install project dependencies, including the CDK CLI, or make cdk available on PATH. Configure AWS credentials with read access to CloudFormation in the target account and region.',
  terraform: 'Install Terraform on PATH, run terraform init in the project folder, and configure the workspace, variables, and credentials needed by the project.',
};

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
costs.addEventListener('change', () => send('costs', costs.checked));
copy.addEventListener('click', () => send('copy'));
openReport.addEventListener('click', () => send('openReport'));
output.addEventListener('click', () => send('output'));
byId('settings').addEventListener('submit', event => {
  event.preventDefault();
  if (!generate.disabled) send('generate');
});

window.addEventListener('message', ({ data }) => {
  if (data.type === 'navigate') return showView(data.view);
  folder.value = data.folder;
  folder.title = data.folder;
  for (const option of provider.options) {
    option.disabled = !option.value || !data.detected.includes(option.value);
  }
  provider.value = data.provider;
  costs.checked = data.costs && data.supportsCosts;
  choose.textContent = data.folder ? 'Change folder…' : 'Choose folder…';
  choose.disabled = data.busy || !data.local || !data.hasWorkspace;
  provider.disabled = data.busy || data.detected.length < 2;
  const detected = data.detected.length === 1 && !!data.provider;
  provider.dataset.detected = detected && !data.busy;
  providerHelp.textContent = detected ? 'Detected from the project folder.' : '';
  providerSetup.hidden = !data.provider;
  prerequisites.textContent = tools[data.provider] || '';
  costOptions.hidden = !!data.provider && !data.supportsCosts;
  costs.disabled = data.busy || !!data.blocker || !data.supportsCosts;
  costPrompt.hidden = !costs.checked;
  copy.disabled = costs.disabled;
  generate.disabled = data.busy || !!data.blocker;
  availability.hidden = !data.blocker || data.busy;
  availability.textContent = data.blocker;
  openFolder.hidden = !data.local || data.hasWorkspace || data.busy;
  manageTrust.hidden = !data.local || !data.hasWorkspace || data.trusted || data.busy;
  projectError.textContent = data.feedbackSection === 'project' ? data.message : '';
  costStatus.textContent = data.feedbackSection === 'options' ? data.message : '';
  costStatus.dataset.error = data.showOutput;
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
