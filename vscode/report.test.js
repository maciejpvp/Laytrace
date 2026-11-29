const assert = require('node:assert/strict');
const test = require('node:test');
const { reportHTML } = require('./report');

const assets = {
  source: 'vscode-webview:',
  viewerCSS: 'vscode-webview://media/viewer.css',
  webviewCSS: 'vscode-webview://media/panel.css',
  viewerJS: 'vscode-webview://media/viewer.js',
};
const script = (id, json) => `<script id="laytrace-${id}" type="application/json">${json}</script>`;
const graph = script('data', '{"nodes":[{"name":"\\u003c/script>\\u003cimg src=x>"}],"edges":[]}');
const icons = script('icons', '{}');

test('renders a saved report with the packaged viewer and inert graph and cost data', () => {
  const costs = script('costs', '{"rates":{}}');
  const html = reportHTML(`${graph}${costs}${icons}<script src="https://example.test/untrusted.js"></script>`, assets);

  assert.ok(html.includes(graph));
  assert.ok(html.includes(icons));
  assert.ok(html.includes(costs));
  assert.ok(html.includes(`src="${assets.viewerJS}"`));
  assert.ok(html.includes(`href="${assets.viewerCSS}"`));
  assert.match(html, /worker-src blob:/);
  assert.doesNotMatch(html, /untrusted\.js|<img src=x>|script-src[^;]*unsafe-inline/);
});

test('supports reports without costs and rejects malformed or ambiguous payloads', () => {
  assert.doesNotMatch(reportHTML(graph + icons, assets), /laytrace-costs/);
  assert.throws(() => reportHTML(graph, assets), /missing Laytrace data/);
  assert.throws(() => reportHTML(graph + icons + icons, assets), /duplicate Laytrace data/);
  assert.throws(() => reportHTML(graph + script('icons', '[]'), assets), /invalid Laytrace data/);
});
