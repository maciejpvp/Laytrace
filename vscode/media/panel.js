const vscode = acquireVsCodeApi();
const byId = id => document.getElementById(id);
const folder = byId('folder');
const provider = byId('provider');
const costs = byId('costs');
const generate = byId('generate');
const choose = byId('choose');
const copy = byId('copy');
const costPrompt = byId('cost-prompt');
const availability = byId('availability');
const openReport = byId('open-report');
const output = byId('output');
const status = byId('status');

const applyTheme = () => {
  const light = document.body.matches('.vscode-light, .vscode-high-contrast-light');
  document.documentElement.classList.toggle('dark', !light);
};
new MutationObserver(applyTheme).observe(document.body, { attributes: true, attributeFilter: ['class'] });
applyTheme();

const send = (type, value) => vscode.postMessage({ type, value });
choose.addEventListener('click', () => send('choose'));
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
  folder.value = data.folder;
  folder.title = data.folder;
  provider.value = data.provider;
  costs.checked = data.costs;
  choose.disabled = data.busy || !data.local || !data.hasWorkspace;
  provider.disabled = costs.disabled = data.busy || !data.local;
  costPrompt.hidden = !data.costs;
  copy.disabled = data.busy || !data.folder || !data.provider;
  generate.disabled = data.busy || !data.trusted || !data.folder || !data.provider;
  generate.textContent = data.busy ? 'Generating…' : 'Generate';
  availability.hidden = data.trusted && !!data.folder;
  availability.textContent = !data.local ? 'Open a local workspace to use Laytrace.'
    : !data.trusted ? 'Trust this workspace to generate a report.'
      : 'Open a workspace folder and choose the IaC project.';
  status.textContent = data.message;
  status.dataset.error = data.showOutput;
  openReport.hidden = !data.report;
  output.hidden = !data.showOutput;
});

send('ready');
