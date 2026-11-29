const { spawn } = require('node:child_process');
const { readFile, realpath } = require('node:fs/promises');
const path = require('node:path');
const vscode = require('vscode');
const { bundledCLI, costPrompt, defaultProject, previewInvocation, providersAt } = require('./project');
const { reportHTML } = require('./report');

function activate(context) {
  const output = vscode.window.createOutputChannel('Laytrace');
  const status = vscode.window.createStatusBarItem('laytrace.open', vscode.StatusBarAlignment.Right);
  status.name = 'Laytrace';
  status.text = '$(type-hierarchy) Laytrace';
  status.tooltip = 'Open Laytrace';
  status.command = 'laytrace.open';
  status.show();

  const media = vscode.Uri.joinPath(context.extensionUri, 'media');
  const asset = (webview, name) => webview.asWebviewUri(vscode.Uri.joinPath(media, name)).toString();
  let panel;
  let reportPanel;
  let displayedReport;
  const state = { folder: '', provider: '', costs: false, busy: false, message: '', report: '', showOutput: false };
  const local = () => !vscode.env.remoteName;
  const trusted = () => local() && vscode.workspace.isTrusted;
  const publish = () => {
    const hasWorkspace = vscode.workspace.workspaceFolders?.some(({ uri }) => uri.scheme === 'file') ?? false;
    panel?.webview.postMessage({ ...state, hasWorkspace, local: local(), trusted: trusted() });
  };

  async function selectProject(folder) {
    const detected = folder ? await providersAt(folder) : [];
    Object.assign(state, {
      folder, provider: detected.length === 1 ? detected[0] : '', message: '', report: '', showOutput: false,
    });
  }

  async function workspaceProject(uri) {
    const root = vscode.workspace.getWorkspaceFolder(uri)?.uri;
    if (uri.scheme !== 'file' || root?.scheme !== 'file') {
      throw new Error('Choose a folder in the open local workspace.');
    }
    const [folder, workspace] = await Promise.all([realpath(uri.fsPath), realpath(root.fsPath)]);
    const relative = path.relative(workspace, folder);
    if (relative === '..' || relative.startsWith('..' + path.sep) || path.isAbsolute(relative)) {
      throw new Error('Choose a folder inside the open local workspace.');
    }
    return folder;
  }

  async function openReport(refresh = false) {
    const file = state.report;
    if (!refresh && reportPanel && displayedReport === file) {
      reportPanel.reveal();
      return;
    }
    const saved = await readFile(file, 'utf8');
    const editor = reportPanel ?? vscode.window.createWebviewPanel('laytrace.report', 'Laytrace Report', vscode.ViewColumn.Active, {
      enableScripts: true, retainContextWhenHidden: true, localResourceRoots: [media],
    });
    try {
      const webview = editor.webview;
      webview.html = reportHTML(saved, {
        source: webview.cspSource,
        viewerCSS: asset(webview, 'viewer.css'),
        webviewCSS: asset(webview, 'panel.css'),
        viewerJS: asset(webview, 'viewer.js'),
      });
    } catch (error) {
      if (editor !== reportPanel) editor.dispose();
      throw error;
    }
    if (!reportPanel) {
      reportPanel = editor;
      editor.onDidDispose(() => { reportPanel = undefined; });
    }
    displayedReport = file;
    editor.reveal(vscode.ViewColumn.Active);
  }

  async function generate() {
    state.busy = true;
    state.showOutput = false;
    state.message = 'Generating report…';
    publish();
    try {
      const { args, report } = await previewInvocation(state.folder, state.provider, state.costs, trusted());
      const cwd = await workspaceProject(vscode.Uri.file(state.folder));
      output.appendLine(`\nGenerating ${state.provider} report in ${cwd}`);
      await runPreview(bundledCLI(context.extensionPath), args, cwd, output);
      state.report = report;
      state.message = `Report saved to ${report}`;
      await openReport(true);
    } catch (error) {
      output.appendLine(error.message);
      state.message = error.message;
      state.showOutput = true;
    } finally {
      state.busy = false;
      publish();
    }
  }

  async function receive(message) {
    if (message?.type === 'ready') return publish();
    if (state.busy) return;
    try {
      switch (message?.type) {
        case 'choose': {
          if (!local()) return;
          const selected = await vscode.window.showOpenDialog({
            canSelectFolders: true, canSelectFiles: false, openLabel: 'Select IaC Project',
            defaultUri: state.folder ? vscode.Uri.file(state.folder) : undefined,
          });
          if (selected?.length) {
            await workspaceProject(selected[0]);
            await selectProject(selected[0].fsPath);
          }
          break;
        }
        case 'provider':
          if (['', 'pulumi', 'aws-cdk'].includes(message.value)) state.provider = message.value;
          break;
        case 'costs':
          state.costs = message.value === true;
          break;
        case 'copy':
          if (state.costs && state.folder && state.provider) {
            await vscode.env.clipboard.writeText(costPrompt(state.folder, state.provider, context.extensionPath));
            state.message = 'Prompt copied. Paste it into your coding assistant.';
            state.showOutput = false;
          }
          break;
        case 'generate':
          return generate();
        case 'openReport':
          if (state.report) await openReport();
          break;
        case 'output':
          output.show(true);
          break;
      }
    } catch (error) {
      state.message = error.message;
    }
    publish();
  }

  const open = vscode.commands.registerCommand('laytrace.open', async () => {
    if (panel) {
      panel.reveal();
      return;
    }
    const active = vscode.window.activeTextEditor?.document.uri;
    const root = (active && vscode.workspace.getWorkspaceFolder(active) || vscode.workspace.workspaceFolders?.[0])?.uri;
    const editor = vscode.window.createWebviewPanel('laytrace', 'Laytrace', vscode.ViewColumn.Active, {
      enableScripts: true, retainContextWhenHidden: true, localResourceRoots: [media],
    });
    panel = editor;
    const messages = editor.webview.onDidReceiveMessage(receive);
    editor.onDidDispose(() => {
      messages.dispose();
      panel = undefined;
    });
    if (local() && root?.scheme === 'file' && !state.folder && !state.busy) {
      try {
        const folder = await defaultProject(root.fsPath, active?.scheme === 'file' ? active.fsPath : undefined);
        await selectProject(folder);
      } catch (error) {
        state.message = error.message;
      }
    }
    const html = await readFile(vscode.Uri.joinPath(media, 'panel.html').fsPath, 'utf8');
    if (panel !== editor) return;
    const webview = editor.webview;
    webview.html = html
      .replaceAll('{{cspSource}}', webview.cspSource)
      .replace('{{viewerStyle}}', asset(webview, 'viewer.css'))
      .replace('{{style}}', asset(webview, 'panel.css'))
      .replace('{{script}}', asset(webview, 'panel.js'))
      .replace('{{brandDark}}', asset(webview, 'lockup-dark.svg'))
      .replace('{{brandLight}}', asset(webview, 'lockup-light.svg'));
  });
  context.subscriptions.push(status, output, open,
    vscode.workspace.onDidGrantWorkspaceTrust(publish), vscode.workspace.onDidChangeWorkspaceFolders(publish));
}

function runPreview(executable, args, cwd, output) {
  return new Promise((resolve, reject) => {
    const child = spawn(executable, args, { cwd, windowsHide: true, stdio: ['ignore', 'pipe', 'pipe'] });
    for (const stream of [child.stdout, child.stderr]) {
      stream.setEncoding('utf8');
      stream.on('data', text => output.append(text));
    }
    child.on('error', error => reject(new Error(`Unable to run bundled Laytrace (${error.code}).`)));
    child.on('close', (code, signal) => {
      if (code === 0) resolve();
      else reject(new Error(`Laytrace preview failed (${signal || `exit ${code}`}).`));
    });
  });
}

module.exports = { activate };
