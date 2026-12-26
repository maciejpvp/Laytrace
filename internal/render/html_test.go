package render

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"html"
	"regexp"
	"strings"
	"testing"

	"laytrace/internal/graph"
)

func TestHTMLTextEscaping(t *testing.T) {
	g := graph.Graph{SchemaVersion: 1, Nodes: []graph.Node{{ID: "a", Name: `</script><script>alert(1)</script>`, Type: "test"}, {ID: "b", Name: "target", Type: "test"}}, Edges: []graph.Edge{{From: "a", To: "b", Kind: graph.DependsOn, Evidence: []graph.Evidence{{Source: "test", Property: `<img src=x onerror=alert(1)>`, Label: `</script><script>alert(1)</script>`, Details: `<img src=x onerror=alert(1)>`}}}}}
	var out bytes.Buffer
	if err := HTML(&out, g, nil, true); err != nil {
		t.Fatal(err)
	}
	result := out.String()
	if strings.Contains(result, `</script><script>alert(1)</script>`) || strings.Contains(result, `<img src=x`) || !strings.Contains(result, `\u003cscript\u003e`) {
		t.Fatal("unsafe script embedding")
	}
	matches := regexp.MustCompile(`(?s)<script id="laytrace-data" type="application/json">(.*?)</script>`).FindStringSubmatch(result)
	if len(matches) != 2 {
		t.Fatal("missing embedded graph")
	}
	var decoded graph.Graph
	if err := json.Unmarshal([]byte(matches[1]), &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Nodes[0].Name != g.Nodes[0].Name {
		t.Fatal("node label changed")
	}
	if strings.Contains(result, "<script src=") || strings.Count(result, "<link ") != 1 || !strings.Contains(html.UnescapeString(result), `href="data:image/svg+xml;base64,`+base64.StdEncoding.EncodeToString(favicon)+`"`) {
		t.Fatal("external assets")
	}

}

func TestSimulationLabel(t *testing.T) {
	g := graph.Graph{SchemaVersion: 1, Simulated: true, Nodes: []graph.Node{{ID: "a", Name: "planned", Type: "test", Change: graph.Create}}}
	var out bytes.Buffer
	if err := HTML(&out, g, nil, true); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "SIMULATION") || !strings.Contains(out.String(), `"simulated":true`) {
		t.Fatal("simulation is not clearly labeled")
	}
}

func TestOfflineIconsAndEnglishInterface(t *testing.T) {
	var out bytes.Buffer
	g := graph.Graph{SchemaVersion: 1, Nodes: []graph.Node{{ID: "a", Type: "aws_s3_bucket", Name: "bucket", Provider: "aws", Service: "s3"}}}
	if err := HTML(&out, g, nil, true); err != nil {
		t.Fatal(err)
	}
	result := out.String()
	if !strings.Contains(result, `<html lang="en" class="dark">`) || !strings.Contains(result, "img-src data:") ||
		!strings.Contains(result, "default-src 'none'") || !strings.Contains(result, "worker-src blob:") {
		t.Fatal("missing English language or offline resource policy")
	}
	payload := regexp.MustCompile(`atob\("([A-Za-z0-9+/=]+)"\)`).FindStringSubmatch(result)
	if len(payload) != 2 || len(result) >= len(viewerJS)/2 {
		t.Fatal("expected a compressed offline viewer")
	}
	reader, err := gzip.NewReader(base64.NewDecoder(base64.StdEncoding, strings.NewReader(payload[1])))
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	var assets []string
	if err := json.NewDecoder(reader).Decode(&assets); err != nil {
		t.Fatal(err)
	}
	if len(assets) != 3 || assets[0] != css || assets[1] != shadcnNotice+"\n\n"+dependencyNotices ||
		!strings.Contains(assets[1], "## elkjs - ") || assets[2] != viewerJS {
		t.Fatal("embedded viewer or licenses changed")
	}
	match := regexp.MustCompile(`<script id="laytrace-icons" type="application/json">(.*?)</script>`).FindStringSubmatch(result)
	if len(match) != 2 {
		t.Fatal("missing embedded icons")
	}
	var icons map[string]string
	if err := json.Unmarshal([]byte(match[1]), &icons); err != nil {
		t.Fatal(err)
	}
	if len(icons) != 1 || icons["s3"] == "" {
		t.Fatal("expected only the S3 service icon")
	}
	for name, uri := range icons {
		prefix := "data:image/svg+xml;base64,"
		if !strings.HasPrefix(uri, prefix) {
			t.Fatalf("external icon: %s", name)
		}
		data, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(uri, prefix))
		if err != nil {
			t.Fatal(err)
		}
		original, err := iconFiles.ReadFile("icons/" + name + ".svg")
		if err != nil || !bytes.Equal(data, original) || !bytes.Contains(data, []byte("<svg")) {
			t.Fatalf("icon artwork changed: %s", name)
		}
	}
}

func TestCDNViewer(t *testing.T) {
	original := viewerRevision
	t.Cleanup(func() { viewerRevision = original })
	viewerRevision = "release-commit"
	g := graph.Graph{SchemaVersion: 1, Nodes: []graph.Node{{ID: "a", Name: "test", Type: "test"}}}
	var online, offline bytes.Buffer
	if err := HTML(&online, g, nil, false); err != nil {
		t.Fatal(err)
	}
	if err := HTML(&offline, g, nil, true); err != nil {
		t.Fatal(err)
	}
	result := online.String()
	for _, expected := range []string{cdnHost + "/gh/maciejpvp/Laytrace@release-commit/", integrity(css), integrity(viewerJS), "crossOrigin", "no-referrer", "--offline"} {
		if !strings.Contains(result, expected) {
			t.Errorf("missing CDN configuration: %s", expected)
		}
	}
	if strings.Contains(result, "atob(") || online.Len() >= offline.Len()/10 {
		t.Fatalf("expected small CDN report, got %d bytes versus %d offline", online.Len(), offline.Len())
	}
	if strings.Contains(offline.String(), cdnHost) {
		t.Fatal("offline report references CDN")
	}
	payload := regexp.MustCompile(`(?s)<script id="laytrace-data" type="application/json">(.*?)</script>`)
	if !bytes.Equal(payload.Find(online.Bytes()), payload.Find(offline.Bytes())) {
		t.Fatal("CDN changed graph data")
	}
}

func TestSourceViewer(t *testing.T) {
	originalRevision, originalMatch := viewerRevision, matchesPublishedViewer
	t.Cleanup(func() { viewerRevision, matchesPublishedViewer = originalRevision, originalMatch })
	viewerRevision = ""
	matchesPublishedViewer = true
	if url := viewerURL(); !strings.Contains(url, "@"+publishedViewerRevision+"/") {
		t.Fatalf("source viewer URL = %q", url)
	}
	matchesPublishedViewer = false
	var out bytes.Buffer
	if err := HTML(&out, graph.Graph{SchemaVersion: 1}, nil, false); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), cdnHost) || !strings.Contains(out.String(), "atob(") {
		t.Fatal("source build with unpublished assets must embed its viewer")
	}
}
