// Package render embeds a self-contained diagram viewer in one HTML file.
package render

import (
	"bytes"
	"compress/gzip"
	"embed"
	"encoding/base64"
	"encoding/json"
	"html/template"
	"io"
	"strings"
	"sync"

	"laytrace/internal/cost"
	"laytrace/internal/graph"
)

//go:embed frontend/dist/viewer.css
var css string

//go:embed frontend/dist/viewer.js
var viewerJS string

//go:embed frontend/dist/licenses.md
var dependencyNotices string

//go:embed frontend/SHADCN-LICENSE.md
var shadcnNotice string

//go:embed frontend/src/assets/brand/favicon.svg
var favicon []byte

//go:embed icons/*.svg
var iconFiles embed.FS

// Keep report JSON directly readable by the VS Code extension and offline tools.
var viewerBundle = sync.OnceValues(func() (string, error) {
	var buf bytes.Buffer
	writer, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if err != nil {
		return "", err
	}
	encoder := json.NewEncoder(writer)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode([]string{css, shadcnNotice + "\n\n" + dependencyNotices, viewerJS}); err != nil {
		return "", err
	}
	if err := writer.Close(); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes()), nil
})

var page = template.Must(template.New("diagram").Parse(`<!doctype html>
<html lang="en" class="dark">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1,viewport-fit=cover">
<meta name="color-scheme" content="dark light">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'unsafe-inline'; worker-src blob:; style-src 'unsafe-inline'; img-src data:">
<title>Laytrace · Infrastructure diagram</title>
<link rel="icon" type="image/svg+xml" href="data:image/svg+xml;base64,{{.Favicon}}">
</head>
<body class="bg-background text-foreground">
<div id="laytrace-root"><span role="status">{{if .Simulated}}SIMULATION · {{end}}Loading diagram…</span></div>
<noscript>This diagram requires JavaScript. All scripts are embedded in this file.</noscript>
<pre id="laytrace-licenses" hidden></pre>
<script id="laytrace-data" type="application/json">{{.Data}}</script>
{{if .Costs}}<script id="laytrace-costs" type="application/json">{{.Costs}}</script>{{end}}
<script id="laytrace-icons" type="application/json">{{.Icons}}</script>
<script>
window.laytraceReady = (async () => {
  const bytes = Uint8Array.from(atob({{.Bundle}}), c => c.charCodeAt(0))
  const stream = new Blob([bytes]).stream().pipeThrough(new DecompressionStream("gzip"))
  const [css, notices, js] = await new Response(stream).json()
  const style = document.createElement("style")
  style.textContent = css
  document.head.append(style)
  document.getElementById("laytrace-licenses").textContent = notices
  const script = document.createElement("script")
  script.textContent = js
  document.body.append(script)
})().catch(error => {
  document.getElementById("laytrace-root").textContent = "Cannot open the diagram. Use a current browser with gzip decompression support."
  throw error
})
</script>
</body>
</html>
`))

func HTML(w io.Writer, g graph.Graph, report *cost.Report) error {
	if err := g.Validate(); err != nil {
		return err
	}
	data, err := json.Marshal(g)
	if err != nil {
		return err
	}
	var costs template.JS
	if report != nil {
		payload, err := json.Marshal(report)
		if err != nil {
			return err
		}
		costs = template.JS(payload)
	}
	files, err := iconFiles.ReadDir("icons")
	if err != nil {
		return err
	}
	icons := map[string]string{}
	used := map[string]bool{}
	for _, node := range g.Nodes {
		used[node.Service] = true
	}
	for _, file := range files {
		service := strings.TrimSuffix(file.Name(), ".svg")
		if !used[service] {
			continue
		}
		data, err := iconFiles.ReadFile("icons/" + file.Name())
		if err != nil {
			return err
		}
		icons[service] = "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString(data)
	}
	iconJSON, err := json.Marshal(icons)
	if err != nil {
		return err
	}
	bundle, err := viewerBundle()
	if err != nil {
		return err
	}
	// Only encoding/json output receives a trusted template type.
	return page.Execute(w, struct {
		Data      template.JS
		Costs     template.JS
		Icons     template.JS
		Bundle    string
		Favicon   string
		Simulated bool
	}{template.JS(data), costs, template.JS(iconJSON), bundle, base64.StdEncoding.EncodeToString(favicon), g.Simulated})
}
