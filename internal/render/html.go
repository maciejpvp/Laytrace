// Package render produces interactive HTML reports with CDN or embedded assets.
package render

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"encoding/json"
	"html/template"
	"io"
	"strings"
	"sync"

	"laytrace/internal/cost"
	"laytrace/internal/diagram"
	"laytrace/internal/graph"
)

//go:embed frontend/dist/icons.json
var diagramIcons []byte

func DiagramIcons() []string {
	var icons []string
	if err := json.Unmarshal(diagramIcons, &icons); err != nil {
		panic(err)
	}
	return icons
}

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

// GoReleaser sets this to the published commit. Source builds leave it empty.
var viewerRevision string

const cdnHost = "https://cdn.jsdelivr.net"
const publishedViewerRevision = "798faa33d1286b75366638052f69afeac6cdefbf"

var cssIntegrity = integrity(css)
var jsIntegrity = integrity(viewerJS)

// Vite preserves CRLF in some licenses while Git stores them with LF.
var matchesPublishedViewer = cssIntegrity == "sha256-cTIwVWd1UGTNW3fxH3BlLVfMKKnz9WBWHkvxWFERkvc=" &&
	jsIntegrity == "sha256-3LQhkCWce5jHGJxA11Sau0klcG9mGSxLLmKhRAmChlk=" &&
	integrity(strings.ReplaceAll(dependencyNotices, "\r\n", "\n")) == "sha256-icUh6kUVBsMwHZ5sFhlFtYC8p4gMqkhXOnU067eha8U="

func viewerURL() string {
	revision := viewerRevision
	if revision == "" {
		if !matchesPublishedViewer {
			return ""
		}
		revision = publishedViewerRevision
	}
	return cdnHost + "/gh/maciejpvp/Laytrace@" + revision + "/internal/render/frontend/dist/"
}

func integrity(content string) string {
	sum := sha256.Sum256([]byte(content))
	return "sha256-" + base64.StdEncoding.EncodeToString(sum[:])
}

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
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'unsafe-inline'{{if .CDN}} https://cdn.jsdelivr.net{{end}}; worker-src blob:; style-src 'unsafe-inline'{{if .CDN}} https://cdn.jsdelivr.net{{end}}; img-src data:">
<meta name="referrer" content="no-referrer">
<title>Laytrace · {{if .Diagram}}{{.Title}}{{else}}Infrastructure diagram{{end}}</title>
<link rel="icon" type="image/svg+xml" href="data:image/svg+xml;base64,{{.Favicon}}">
</head>
<body class="bg-background text-foreground">
<div id="laytrace-root"><span role="status">{{if .Simulated}}SIMULATION · {{end}}Loading diagram…</span></div>
<noscript>This diagram requires JavaScript. {{if .CDN}}Internet access is required to load the viewer.{{else}}All scripts are embedded in this file.{{end}}</noscript>
{{if .CDN}}<div id="laytrace-licenses" hidden><pre>{{.ShadcnNotice}}</pre><a href="{{.CDN}}licenses.md">Viewer dependency licenses</a></div>{{else}}<pre id="laytrace-licenses" hidden></pre>{{end}}
<script id="laytrace-data" type="application/json">{{.Data}}</script>
{{if .Diagram}}<script id="laytrace-diagram" type="application/json">{{.Diagram}}</script>{{end}}
{{if .Costs}}<script id="laytrace-costs" type="application/json">{{.Costs}}</script>{{end}}
<script id="laytrace-icons" type="application/json">{{.Icons}}</script>
<script>
{{if .CDN}}window.laytraceReady = (async () => {
  const load = (element, parent) => new Promise((resolve, reject) => {
    element.crossOrigin = "anonymous"
    element.onload = resolve
    element.onerror = reject
    parent.append(element)
  })
  const style = document.createElement("link")
  style.rel = "stylesheet"
  style.href = {{.CDN}} + "viewer.css"
  style.integrity = {{.CSSIntegrity}}
  const script = document.createElement("script")
  script.src = {{.CDN}} + "viewer.js"
  script.integrity = {{.JSIntegrity}}
  await load(style, document.head)
  await load(script, document.body)
})().catch(error => {
  document.getElementById("laytrace-root").textContent = "Cannot load the diagram from the CDN. Check your internet connection or regenerate the report with --offline."
  throw error
}){{else}}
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
}){{end}}
</script>
</body>
</html>
`))

func HTML(w io.Writer, g graph.Graph, report *cost.Report, offline bool) error {
	return htmlReport(w, g, report, offline, nil)
}

func Diagram(w io.Writer, doc *diagram.Document) error {
	g, err := doc.Graph()
	if err != nil {
		return err
	}
	return htmlReport(w, g, nil, true, doc)
}

func htmlReport(w io.Writer, g graph.Graph, report *cost.Report, offline bool, doc *diagram.Document) error {
	if err := g.Validate(); err != nil {
		return err
	}
	data, err := json.Marshal(g)
	if err != nil {
		return err
	}
	var costs, document template.JS
	var title string
	if doc != nil {
		var authored any = doc
		if doc.V2 != nil {
			authored = doc.V2
		}
		payload, err := json.Marshal(authored)
		if err != nil {
			return err
		}
		if err := diagram.Safe(payload); err != nil {
			return err
		}
		document = template.JS(payload)
		title = doc.Title
	}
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
	if doc != nil {
		var collect func(diagram.View)
		collect = func(view diagram.View) {
			for _, n := range view.Nodes {
				if n.Icon != nil && strings.HasPrefix(*n.Icon, "aws:") {
					used[strings.TrimPrefix(*n.Icon, "aws:")] = true
				}
				if n.Internals != nil {
					collect(*n.Internals)
				}
			}
		}
		collect(doc.View)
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
	var bundle, cdn string
	if !offline {
		cdn = viewerURL()
	}
	if cdn == "" {
		bundle, err = viewerBundle()
		if err != nil {
			return err
		}
	}
	// Only encoding/json output receives a trusted template type.
	return page.Execute(w, struct {
		Data         template.JS
		Costs        template.JS
		Icons        template.JS
		Bundle       string
		CDN          string
		ShadcnNotice string
		CSSIntegrity string
		JSIntegrity  string
		Favicon      string
		Simulated    bool
		Diagram      template.JS
		Title        string
	}{template.JS(data), costs, template.JS(iconJSON), bundle, cdn, shadcnNotice, cssIntegrity, jsIntegrity, base64.StdEncoding.EncodeToString(favicon), g.Simulated, document, title})
}
