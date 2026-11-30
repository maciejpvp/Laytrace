package pulumi

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"laytrace/internal/adapters/preview"
	"laytrace/internal/cost"
	"laytrace/internal/fileio"
	"laytrace/internal/graph"
)

func (Adapter) PreviewStages(_ bool) []string {
	return []string{
		"Checking the Pulumi project and CLI",
		"Running Pulumi preview for the selected stack",
		"Reading Pulumi preview JSON and building the resource graph",
	}
}

// Preview builds a graph from the current Pulumi project.
func (Adapter) Preview(ctx context.Context, advance func(), inventory *cost.Inventory) (graph.Graph, error) {
	if advance != nil {
		advance()
	}
	if _, yamlErr := fileio.StatRegular("Pulumi.yaml"); yamlErr != nil {
		if _, ymlErr := fileio.StatRegular("Pulumi.yml"); ymlErr != nil {
			return graph.Graph{}, errors.New("run preview from a Pulumi project directory containing Pulumi.yaml or Pulumi.yml")
		}
	}
	pulumi, err := exec.LookPath("pulumi")
	if err != nil {
		return graph.Graph{}, errors.New("Pulumi CLI not found on PATH. Install Pulumi or make it available on PATH")
	}
	result, cleanup, err := fileio.CreateScratch("laytrace-preview-*.json")
	if err != nil {
		return graph.Graph{}, errors.New("cannot create temporary preview")
	}
	defer cleanup()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	command := exec.CommandContext(ctx, pulumi, "preview", "--json", "--show-sames", "--non-interactive")
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, "PULUMI_ENABLE_STREAMING_JSON_PREVIEW=") {
			command.Env = append(command.Env, entry)
		}
	}
	command.Env = append(command.Env, "PULUMI_ENABLE_STREAMING_JSON_PREVIEW=false")
	command.Stdout = result
	command.WaitDelay = 2 * time.Second
	// Pulumi diagnostics may contain secrets; do not forward them to logs.
	var diagnostics preview.Tail
	command.Stderr = &diagnostics
	if advance != nil {
		advance()
	}
	if err := command.Run(); err != nil {
		return graph.Graph{}, preview.CommandError(ctx, err, "Pulumi preview",
			"Run pulumi preview in the project folder to check login, stack selection, and project dependencies.",
			pulumiHint(string(diagnostics)))
	}
	if advance != nil {
		advance()
	}
	if _, err := result.Seek(0, io.SeekStart); err != nil {
		return graph.Graph{}, errors.New("cannot read temporary preview")
	}
	g, err := readSources(inventory, Source{Reader: result})
	if err != nil {
		return graph.Graph{}, fmt.Errorf("cannot read Pulumi preview result: %w", err)
	}
	if err := result.Close(); err != nil {
		return graph.Graph{}, errors.New("cannot close temporary preview")
	}
	return g, nil
}

func pulumiHint(diagnostics string) string {
	message := strings.ToLower(diagnostics)
	switch {
	case strings.Contains(message, "no stack selected"), strings.Contains(message, "no stack is currently selected"):
		return "No Pulumi stack is selected. Run pulumi stack select in the project folder."
	case strings.Contains(message, "pulumi_access_token must be set"),
		strings.Contains(message, "please log in using `pulumi login`"):
		return "Pulumi authentication is required. Run pulumi login for the project backend or configure its access token."
	default:
		return ""
	}
}
