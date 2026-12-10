const { readFile, realpath } = require('node:fs/promises');
const path = require('node:path');
const vscode = require('vscode');
const {
  bundledCLI, containsFolder, costPrompt, defaultProject, previewInvocation, projectBlocker, providersAt,
  pulumiStacks, runPreview, scanProjects, supportsChangeRules, supportsCosts,
} = require('./project');
const { reportHTML } = require('./report');

function activate(context) {
  const output = vscode.window.createOutputChannel('Laytrace');
  const status = vscode.window.createStatusBarItem('laytrace.open', vscode.StatusBarAlignment.Right);
  status.name = 'Laytrace';
  status.text = '$(type-hierarchy) Laytrace';
  status.tooltip = 'Open Laytrace to preview infrastructure changes';
  status.command = 'laytrace.open';
  status.show();

  const media = vscode.Uri.joinPath(context.extensionUri, 'media');
  const asset = (webview, name) => webview.asWebviewUri(vscode.Uri.joinPath(media, name)).toString();
  let panel;
  let entryView;
  let samplePanel;
  let reportPanel;
  let displayedReport;
  let handling = false;
  const state = {
    folder: '', detected: [], provider: '', costs: false, busy: false, message: '', report: '', showOutput: false,
    feedbackSection: 'output', sampleError: '', failedStep: '', scanning: false, scanComplete: false, targets: [],
    changeRulesPath: '',
  };
  const local = () => !vscode.env.remoteName;
  const trusted = () => local() && vscode.workspace.isTrusted;
  const projectStatus = () => {
    const hasWorkspace = vscode.workspace.workspaceFolders?.some(({ uri }) => uri.scheme === 'file') ?? false;
    const workspace = { hasWorkspace, local: local(), trusted: trusted() };
    const folder = state.folder && vscode.workspace.getWorkspaceFolder(vscode.Uri.file(state.folder)) ? state.folder : '';
    return { ...workspace, blocker: projectBlocker({ ...state, ...workspace, folder }) };
  };
  const costAvailable = () => (!state.scanComplete && supportsCosts(state.provider)) || state.targets.some(target => target.included);
  const rulesAvailable = () => supportsChangeRules(state.scanComplete ? '' : state.provider, state.targets);
  const publish = () => panel?.webview.postMessage({
    ...state, ...projectStatus(), supportsCosts: costAvailable(), supportsChangeRules: rulesAvailable(),
  });

  function showError(error, prefix = '', section = 'output') {
    state.message = prefix + error.message;
    state.showOutput = true;
    state.feedbackSection = section;
    state.failedStep = '';
    output.appendLine(state.message);
  }

  async function selectProject(folder) {
    const detected = folder ? await providersAt(folder) : [];
    const sameFolder = folder === state.folder;
    Object.assign(state, {
      folder, detected, provider: detected.length === 1 ? detected[0] : '',
      targets: [], scanComplete: false, message: '', report: sameFolder ? state.report : '', showOutput: false,
      changeRulesPath: sameFolder ? state.changeRulesPath : '',
    });
  }

  async function findProject() {
    if (!local() || state.busy || state.scanning) return;
    try {
      if (state.folder && vscode.workspace.getWorkspaceFolder(vscode.Uri.file(state.folder))) return;
      const active = vscode.window.activeTextEditor?.document.uri;
      const roots = vscode.workspace.workspaceFolders;
      const root = (active && vscode.workspace.getWorkspaceFolder(active)?.uri)
        || roots?.find(({ uri }) => uri.scheme === 'file')?.uri;
      const folder = root?.scheme === 'file'
        ? await defaultProject(root.fsPath, active?.scheme === 'file' ? active.fsPath : undefined)
        : '';
      await selectProject(folder);
    } catch (error) {
      showError(error, 'Could not detect the project. Choose its folder manually. ', 'project');
    }
  }

  async function workspaceProject(uri) {
    const root = vscode.workspace.getWorkspaceFolder(uri)?.uri;
    if (uri.scheme !== 'file' || root?.scheme !== 'file') {
      throw new Error('Choose a folder in the open local workspace.');
    }
    const [folder, workspace] = await Promise.all([realpath(uri.fsPath), realpath(root.fsPath)]);
    if (!containsFolder(workspace, folder)) {
      throw new Error('Choose a folder inside the open local workspace.');
    }
    return folder;
  }

  async function discoverTargets(direct) {
    if (!trusted() || !state.folder || (direct && (state.scanComplete || state.provider !== 'pulumi'))) return;
    const root = await workspaceProject(vscode.Uri.file(state.folder));
    Object.assign(state, { scanning: true, message: '', showOutput: false });
    publish();
    try {
      const projects = direct ? [{ provider: 'pulumi', directory: root }]
        : await scanProjects(root, bundledCLI(context.extensionPath));
      const targets = [];
      for (const project of projects) {
        const { provider, directory } = project;
        const location = path.relative(root, directory) || '.';
        const name = path.basename(directory);
        if (provider === 'pulumi') {
          try {
            const canonical = await realpath(directory);
            if (!containsFolder(root, canonical) || !(await providersAt(canonical)).includes('pulumi')) {
              throw new Error('The Pulumi project must be inside the report folder.');
            }
            for (const stack of await pulumiStacks(canonical)) {
              targets.push({ ...project, directory: canonical, stack, name: stack, location });
            }
          } catch (error) {
            targets.push({ ...project, name, location, problem: error.message });
          }
        } else {
          targets.push({ ...project, name, location });
        }
      }
      for (const target of targets) {
        target.included = !target.problem && state.targets.some(previous =>
          previous.included && previous.provider === target.provider &&
          previous.directory === target.directory && previous.stack === target.stack);
      }
      Object.assign(state, { targets, scanComplete: !direct });
    } finally {
      state.scanning = false;
    }
  }

  function showReport(saved, editor, id, title) {
    const existing = editor;
    editor ??= vscode.window.createWebviewPanel(id, title, vscode.ViewColumn.Active, {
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
      if (!existing) editor.dispose();
      throw error;
    }
    editor.reveal(vscode.ViewColumn.Active);
    return editor;
  }

  async function openReport(refresh = false) {
    const file = state.report;
    if (!refresh && reportPanel && displayedReport === file) return reportPanel.reveal();
    const saved = await readFile(file, 'utf8');
    const editor = showReport(saved, reportPanel, 'laytrace.report', 'Laytrace Report');
    if (!reportPanel) {
      reportPanel = editor;
      editor.onDidDispose(() => { reportPanel = undefined; });
    }
    displayedReport = file;
  }

  let openingSample = false;
  async function openSample() {
    if (samplePanel) return samplePanel.reveal();
    if (openingSample) return;
    openingSample = true;
    try {
      const saved = await readFile(vscode.Uri.joinPath(media, 'sample.html').fsPath, 'utf8');
      samplePanel = showReport(saved, undefined, 'laytrace.sample', 'Laytrace Sample Report');
      samplePanel.onDidDispose(() => { samplePanel = undefined; });
    } finally {
      openingSample = false;
    }
  }

  async function generate() {
    if (projectStatus().blocker) return;
    state.busy = true;
    state.showOutput = false;
    state.failedStep = '';
    state.feedbackSection = 'output';
    state.message = 'Generating report…';
    let currentStep = '';
    publish();
    try {
      const cwd = await workspaceProject(vscode.Uri.file(state.folder));
      const { args, report } = await previewInvocation(cwd, state.provider, state.costs, trusted(), state.targets, state.changeRulesPath);
      output.appendLine(`\nGenerating infrastructure report in ${cwd}`);
      await runPreview(bundledCLI(context.extensionPath), args, cwd, output, step => {
        currentStep = step;
        state.message = step;
        publish();
      });
      state.report = report;
      state.message = `Report saved to ${report}`;
      try {
        await openReport(true);
      } catch (error) {
        displayedReport = undefined;
        showError(error, `Report saved to ${report}. Could not open it in VS Code. Try Open report or open the HTML file directly. `);
      }
    } catch (error) {
      showError(error);
      state.failedStep = currentStep;
    } finally {
      state.busy = false;
    }
  }

  async function receive(message) {
    if (message?.type === 'ready') {
      panel?.webview.postMessage({ type: 'navigate', view: entryView });
      return publish();
    }
    if (message?.type === 'output') return output.show(true);
    if (handling) return;
    handling = true;
    try {
      switch (message?.type) {
        case 'openFolder':
          if (local()) await vscode.commands.executeCommand('workbench.action.files.openFolder');
          break;
        case 'manageTrust':
          if (local()) await vscode.commands.executeCommand('workbench.trust.manage');
          break;
        case 'sample':
          if (state.sampleError && state.message === state.sampleError) {
            Object.assign(state, { message: '', showOutput: false });
          }
          state.sampleError = '';
          try {
            await openSample();
          } catch (error) {
            showError(error, 'Could not open the sample report. ');
            state.sampleError = state.message;
          }
          break;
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
          if (!state.scanComplete && (state.detected.includes(message.value) || message.value === '')) {
            Object.assign(state, { provider: message.value, targets: [], scanComplete: false, message: '', showOutput: false });
          }
          break;
        case 'scan':
          await discoverTargets(false);
          break;
        case 'addStacks':
          await discoverTargets(true);
          break;
        case 'includeTarget': {
          const { index, checked } = message.value ?? {};
          const target = Number.isInteger(index) && state.targets[index];
          if (target && !target.problem) target.included = checked === true;
          break;
        }
        case 'costs':
          if (costAvailable()) {
            Object.assign(state, { costs: message.value === true, message: '', showOutput: false });
          }
          break;
        case 'chooseChangeRules': {
          if (projectStatus().blocker || !rulesAvailable()) break;
          const folder = state.folder;
          const [file] = await vscode.window.showOpenDialog({
            canSelectFiles: true, canSelectFolders: false, canSelectMany: false,
            filters: { JSON: ['json'] }, openLabel: 'Select Change Rules',
            defaultUri: vscode.Uri.file(state.changeRulesPath ? path.dirname(state.changeRulesPath) : state.folder),
          }) ?? [];
          if (!file || state.folder !== folder || projectStatus().blocker || !rulesAvailable()) break;
          if (file.scheme !== 'file') throw new Error('Choose a local JSON rules file.');
          Object.assign(state, { changeRulesPath: file.fsPath, message: '', showOutput: false });
          break;
        }
        case 'clearChangeRules':
          Object.assign(state, { changeRulesPath: '', message: '', showOutput: false });
          break;
        case 'copy':
          if (!state.scanComplete && state.costs && state.folder && supportsCosts(state.provider)) {
            await vscode.env.clipboard.writeText(costPrompt(state.folder, state.provider, context.extensionPath));
            state.message = 'Prompt copied. Paste it into your coding assistant.';
            state.showOutput = false;
            state.feedbackSection = 'options';
          }
          break;
        case 'generate':
          await generate();
          break;
        case 'openReport':
          if (state.report) {
            try {
              await openReport();
              Object.assign(state, { message: `Opened ${state.report}`, showOutput: false, feedbackSection: 'output' });
            } catch (error) {
              showError(error, 'Could not open the saved report. Generate it again if the file was moved or deleted. ');
            }
          }
          break;
      }
    } catch (error) {
      const section = ['choose', 'openFolder', 'manageTrust', 'scan', 'addStacks'].includes(message?.type) ? 'project'
        : ['copy', 'chooseChangeRules'].includes(message?.type) ? 'options' : 'output';
      showError(error, '', section);
    } finally {
      handling = false;
      publish();
    }
  }

  async function openPanel(view) {
    entryView = view;
    if (panel) {
      const project = !handling && !state.detected.length && vscode.window.activeTextEditor ? findProject() : undefined;
      panel.reveal();
      panel.webview.postMessage({ type: 'navigate', view });
      if (project) {
        await project;
        publish();
      }
      return;
    }
    const project = findProject();
    const editor = vscode.window.createWebviewPanel('laytrace', 'Laytrace', vscode.ViewColumn.Active, {
      enableScripts: true, retainContextWhenHidden: true, localResourceRoots: [media],
    });
    panel = editor;
    const messages = editor.webview.onDidReceiveMessage(receive);
    editor.onDidDispose(() => {
      messages.dispose();
      panel = undefined;
    });
    let html;
    try {
      html = await readFile(vscode.Uri.joinPath(media, 'panel.html').fsPath, 'utf8');
      await project;
    } catch (error) {
      editor.dispose();
      showError(error, 'Could not open the Laytrace setup. Reinstall the extension and try again. ');
      vscode.window.showErrorMessage(state.message);
      return;
    }
    if (panel !== editor) return;
    const webview = editor.webview;
    webview.html = html
      .replaceAll('{{cspSource}}', webview.cspSource)
      .replace('{{viewerStyle}}', asset(webview, 'viewer.css'))
      .replace('{{style}}', asset(webview, 'panel.css'))
      .replace('{{script}}', asset(webview, 'panel.js'))
      .replace('{{brandDark}}', asset(webview, 'lockup-dark.svg'))
      .replace('{{brandLight}}', asset(webview, 'lockup-light.svg'))
      .replace('{{sampleDark}}', asset(webview, 'sample-report.png'))
      .replace('{{sampleLight}}', asset(webview, 'sample-report-light.png'))
      .replace('{{statusImage}}', asset(webview, 'walkthrough-status.png'));
  }
  const openGuide = () => openPanel('welcome');
  context.subscriptions.push(status, output,
    vscode.commands.registerCommand('laytrace.open', () => openPanel('project')),
    vscode.commands.registerCommand('laytrace.gettingStarted', openGuide),
    vscode.commands.registerCommand('laytrace.openSample', async () => {
      try {
        await openSample();
      } catch (error) {
        vscode.window.showErrorMessage(`Could not open the Laytrace sample report. ${error.message}`);
      }
    }),
    vscode.workspace.onDidGrantWorkspaceTrust(publish),
    vscode.workspace.onDidChangeWorkspaceFolders(async () => {
      if (panel) {
        await findProject();
        publish();
      }
    }));

  if (!context.globalState.get('welcomeShown')) {
    void context.globalState.update('welcomeShown', true).then(async () => {
      const action = await vscode.window.showInformationMessage(
        'Start Laytrace from the right side of the status bar or run Laytrace: Open from the Command Palette.',
        'Getting Started',
      );
      if (action) await openGuide();
    }).catch(error => output.appendLine(error.message));
  }
}

module.exports = { activate };
