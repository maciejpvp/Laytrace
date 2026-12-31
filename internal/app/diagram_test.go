package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"laytrace/internal/diagram"
	"laytrace/internal/render"
)

func TestDiagramRoundTrip(t *testing.T) {
	var a App
	report := filepath.Join(t.TempDir(), "diagram.html")
	if _, err := a.Diagram("../../docs/examples/architecture.example.json", report); err != nil {
		t.Fatal(err)
	}
	doc, err := readDiagram(report, report+".png", true)
	if err != nil {
		t.Fatal(err)
	}
	g, err := doc.Graph()
	if err != nil || len(g.Nodes) != 8 || len(g.Edges) != 9 || len(doc.Workflows) != 2 {
		t.Fatal("unexpected overview", err)
	}
	steps := doc.Workflows[0].Steps
	branch := steps[len(steps)-1]
	if len(steps) != 5 || len(branch.Yes) != 1 || branch.Yes[0].Label != "Delete image" || len(branch.No) != 5 || branch.No[4].To != "index" {
		t.Fatal("unexpected processing branches")
	}
	for _, s := range steps[:4] {
		if s.Message == nil || s.To == "index" {
			t.Fatalf("unexpected processing step %+v", s)
		}
	}
	for _, s := range doc.Workflows[1].Steps {
		if s.Message == nil {
			t.Fatal("unexpected search branch")
		}
	}
	if len(doc.Workflows[1].Steps) != 8 || doc.Workflows[1].Steps[7].To != "browser" {
		t.Fatal("missing response")
	}
	doc.Title = `</script><script>window.pwned=1</script>`
	var page bytes.Buffer
	if err := render.Diagram(&page, doc); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(page.String(), doc.Title) {
		t.Fatal("unescaped title")
	}
	data, err := embeddedDiagram(&page)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := diagram.Read(bytes.NewReader(data), render.DiagramIcons())
	if err != nil || decoded.Title != doc.Title {
		t.Fatal("title round trip failed", err)
	}
}

func TestLegacyAuthenticationDescriptions(t *testing.T) {
	const definition = `{"schemaVersion":1,"title":"Login","nodes":[{"id":"a","name":"API","errors":{"INVALID_TOKEN":"The session has expired"}}],
		"connections":[{"from":"a","to":"a","label":"Validate","details":{"authentication":"Bearer authentication required"}}]}`
	dir := t.TempDir()
	input, report := filepath.Join(dir, "login.json"), filepath.Join(dir, "login.html")
	if err := os.WriteFile(input, []byte(definition), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := new(App).Diagram(input, report); err != nil {
		t.Fatal(err)
	}
	doc, err := readDiagram(report, report+".png", true)
	if err != nil || doc.Connections[0].Details.Authentication != "Bearer authentication required" {
		t.Fatal("lost authentication description during snapshot validation", err)
	}
	if doc.Nodes[0].Errors["INVALID_TOKEN"] != "The session has expired" {
		t.Fatal("lost error description during snapshot validation")
	}
}

func TestRejectAmbiguousReport(t *testing.T) {
	const script = `<script id="laytrace-diagram" type="application/json">{}</script>`
	for _, bad := range []string{script + script, strings.TrimSuffix(script, "</script>"), strings.Replace(script, "application/json", "text/javascript", 1)} {
		if _, err := embeddedDiagram(strings.NewReader(bad)); err == nil {
			t.Fatal("accepted malformed script")
		}
	}
}

func TestSnapshotRejectsInvalidJSONText(t *testing.T) {
	const script = `<script id="laytrace-diagram" type="application/json">
		{"schemaVersion":1,"title":"Te` + "\x00" + `st","nodes":[{"id":"a","name":"A"}],"connections":[]}
	</script>`
	report := filepath.Join(t.TempDir(), "invalid.html")
	if err := os.WriteFile(report, []byte(script), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := readDiagram(report, report+".png", true); err == nil {
		t.Fatal("accepted a raw NUL inside a JSON string")
	}
}

func TestSnapshotCancellationPreservesOutput(t *testing.T) {
	var a App
	dir := t.TempDir()
	output := filepath.Join(dir, "snapshot.png")
	if err := os.WriteFile(output, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LAYTRACE_BROWSER", filepath.Join(dir, "missing"))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	expired, stop := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	defer stop()
	const report = "../../docs/examples/laytrace/laytrace.html"
	options := SnapshotOptions{Theme: "dark"}
	if _, err := a.Snapshot(ctx, report, output, options); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
	if _, err := a.Snapshot(expired, report, output, options); err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("expected timeout, got %v", err)
	}
	if got, err := os.ReadFile(output); err != nil || string(got) != "original" {
		t.Fatal("cancellation changed the PNG")
	}
}

func TestSnapshotIgnoresInputScripts(t *testing.T) {
	if os.Getenv("LAYTRACE_BROWSER") == "" {
		t.Skip("set LAYTRACE_BROWSER for Chromium integration")
	}
	var a App
	dir := t.TempDir()
	report := filepath.Join(dir, "input.html")
	output := filepath.Join(dir, "snapshot.png")
	if _, err := a.Diagram("../../docs/examples/desktop.json", report); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(report)
	if err != nil {
		t.Fatal(err)
	}
	options := SnapshotOptions{Theme: "light", Size: "960x540", Workflow: "save"}
	take := func() []byte {
		t.Helper()
		view, err := a.Snapshot(context.Background(), report, output, options)
		if err != nil || view != "save" {
			t.Fatal(view, err)
		}
		data, err := os.ReadFile(output)
		if err != nil {
			t.Fatal(err)
		}
		config, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil || config.Width != 960 || config.Height != 540 {
			t.Fatal("wrong dimensions", err)
		}
		return data
	}
	clean := take()
	// If executed, this navigates away before the viewer loads.
	hostile := append([]byte(`<script>location.replace('about:blank')</script>`), before...)
	if err := os.WriteFile(report, hostile, 0600); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(clean, take()) {
		t.Fatal("unrelated report script affected snapshot")
	}
}

func TestPaymentDiagramRoundTrip(t *testing.T) {
	var a App
	report := filepath.Join(t.TempDir(), "payment.html")
	if _, err := a.Diagram("../../docs/examples/payment-api.json", report); err != nil {
		t.Fatal(err)
	}
	doc, err := readDiagram(report, report+".png", true)
	if err != nil {
		t.Fatal(err)
	}
	payment := doc.Nodes[2]
	if len(payment.Internals.Nodes) != 5 || *doc.Connections[1].Details.TargetFunction != payment.Functions[0].ID ||
		*doc.Workflows[0].Steps[5].Yes[0].Operation != "record" {
		t.Fatal("lost implementation, operation or branch")
	}
	const hostile = "</script><script>alert('example')</script>"
	payment.Functions[0].Code = hostile
	// Explicitly empty fields override the handler's default contract.
	doc.Connections[1].Details.Errors = map[string]string{}
	doc.Connections[1].Details.Source = new("")
	var page bytes.Buffer
	if err := render.Diagram(&page, doc); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(page.String(), hostile) {
		t.Fatal("embedded executable code")
	}
	data, err := embeddedDiagram(&page)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := diagram.Read(bytes.NewReader(data), render.DiagramIcons())
	if err != nil || decoded.Nodes[2].Functions[0].Code != hostile {
		t.Fatal("lost source text", err)
	}
	details := decoded.Connections[1].Details
	if details.Errors == nil || details.Source == nil || *details.Source != "" {
		t.Fatal("lost explicit overrides for handler errors or source")
	}
}

func TestCatalogRoundTrip(t *testing.T) {
	input := "../../docs/examples/architecture-v2.json"
	output := filepath.Join(t.TempDir(), "app.html")
	doc, err := new(App).Diagram(input, output)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := readDiagram(output, output+".png", true)
	if err != nil || !reflect.DeepEqual(decoded.V2, doc.V2) {
		t.Fatal("catalog changed", err)
	}
	// HTML escaping can make a valid document several times larger.
	for i := range 230 {
		id := fmt.Sprintf("extra%d", i)
		doc.V2.Nodes = append(doc.V2.Nodes, diagram.Component{Node: diagram.Node{
			Identity: diagram.Identity{ID: id, Name: id}, Contract: diagram.Contract{Notes: diagram.Notes{Code: strings.Repeat("<", 4000)}},
		}})
	}
	var page bytes.Buffer
	if err := render.Diagram(&page, doc); err != nil {
		t.Fatal(err)
	}
	payload, err := embeddedDiagram(&page)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := diagram.Read(bytes.NewReader(payload), render.DiagramIcons()); err != nil {
		t.Fatal(err)
	}
}
