function reportHTML(saved, assets) {
  const payloads = new Map();
  const tags = saved.matchAll(/<script id="(laytrace-(?:data|icons|costs))" type="application\/json">([\s\S]*?)<\/script>/g);
  for (const [, id, contents] of tags) {
    if (payloads.has(id)) throw new Error('The saved report contains duplicate Laytrace data.');
    const data = JSON.parse(contents);
    if (!data || typeof data !== 'object' || Array.isArray(data)) {
      throw new Error('The saved report contains invalid Laytrace data.');
    }
    payloads.set(id, JSON.stringify(data).replaceAll('<', '\\u003c'));
  }
  if (!payloads.has('laytrace-data') || !payloads.has('laytrace-icons')) {
    throw new Error('The saved report is missing Laytrace data.');
  }

  // Only the packaged viewer executes. The workspace HTML supplies JSON, even if edited after generation.
  const data = [...payloads].map(([id, json]) => `<script id="${id}" type="application/json">${json}</script>`).join('\n');
  return `<!doctype html>
<html lang="en" class="dark">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src ${assets.source}; style-src ${assets.source} 'unsafe-inline'; worker-src blob:; img-src data:">
  <title>Laytrace report</title>
  <link rel="stylesheet" href="${assets.viewerCSS}">
  <link rel="stylesheet" href="${assets.webviewCSS}">
  <script src="${assets.viewerJS}" defer></script>
</head>
<body class="bg-background text-foreground">
  <div id="laytrace-root"></div>
  ${data}
</body>
</html>`;
}

module.exports = { reportHTML };
