package terraform

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"laytrace/internal/adapter"
	"laytrace/internal/cost"
	"laytrace/internal/fileio"
	"laytrace/internal/graph"
)

func (Adapter) PreviewStages(bool) []string {
	return []string{
		"Checking the Terraform project and CLI",
		"Running Terraform plan for the selected workspace",
		"Reading Terraform plan JSON and dependencies",
	}
}

func (a Adapter) WithPreviewDirectory(directory string) adapter.Provider {
	a.directory = directory
	return a
}

func (a Adapter) Preview(ctx context.Context, advance func(), inventory *cost.Inventory) (graph.Graph, error) {
	adapter.Advance(advance)
	directory := a.directory
	if directory == "" {
		directory = "."
	}
	if !hasConfiguration(directory) {
		return graph.Graph{}, errors.New("run preview from a Terraform project directory containing a .tf or .tf.json file")
	}
	terraformPath, err := exec.LookPath("terraform")
	if err != nil {
		return graph.Graph{}, errors.New("Terraform CLI not found on PATH. Install Terraform or make it available on PATH")
	}
	scratch, err := os.MkdirTemp("", "laytrace-terraform-")
	if err != nil {
		return graph.Graph{}, errors.New("cannot create temporary Terraform plan directory")
	}
	defer os.RemoveAll(scratch)

	ctx, cancel := context.WithTimeout(ctx, adapter.PreviewTimeout)
	defer cancel()
	planPath := filepath.Join(scratch, "tfplan")
	plan := adapter.CommandContext(ctx, terraformPath, "plan", "-input=false", "-no-color", "-detailed-exitcode", "-out="+planPath, "-refresh=true")
	plan.Dir = directory
	// Provider output and the saved plan can contain plaintext secrets.
	var diagnostics adapter.Tail
	plan.Stderr = &diagnostics
	adapter.Advance(advance)
	if err := plan.Run(); err != nil {
		// With -detailed-exitcode, 2 means the plan succeeded and contains changes.
		var exit *exec.ExitError
		if ctx.Err() != nil || !errors.As(err, &exit) || exit.ExitCode() != 2 {
			return graph.Graph{}, adapter.CommandError(ctx, err, "Terraform plan",
				"Run terraform plan in the project folder to check its diagnostics.", terraformHint(string(diagnostics)))
		}
	}
	if _, err := fileio.StatRegular(planPath); err != nil {
		return graph.Graph{}, errors.New("Terraform did not write a saved plan")
	}

	result, err := os.CreateTemp(scratch, "plan-*.json")
	if err != nil {
		return graph.Graph{}, errors.New("cannot create temporary Terraform plan JSON")
	}
	defer result.Close()
	adapter.Advance(advance)
	show := adapter.CommandContext(ctx, terraformPath, "show", "-json", planPath)
	show.Dir = directory
	show.Stdout = result
	if err := show.Run(); err != nil {
		return graph.Graph{}, adapter.CommandError(ctx, err, "Terraform show",
			"Check that the Terraform workspace and its provider plugins are initialized.", "")
	}
	if _, err := result.Seek(0, io.SeekStart); err != nil {
		return graph.Graph{}, errors.New("cannot read temporary Terraform plan JSON")
	}
	dependencyGraph := adapter.CommandContext(ctx, terraformPath, "graph", "-type=plan", "-plan="+planPath)
	dependencyGraph.Dir = directory
	dependencies, err := dependencyGraph.Output()
	if err != nil {
		return graph.Graph{}, adapter.CommandError(ctx, err, "Terraform graph",
			"Check that the Terraform workspace and its provider plugins are initialized.", "")
	}
	g, err := a.readPlan(result, bytes.NewReader(dependencies), readPreviewSources(directory), inventory)
	if err != nil {
		return graph.Graph{}, fmt.Errorf("cannot read Terraform preview result: %w", err)
	}
	return g, nil
}

func hasConfiguration(directory string) bool {
	entries, err := os.ReadDir(directory)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		name := entry.Name()
		if configurationFilename(name) {
			if _, err := fileio.StatRegular(filepath.Join(directory, name)); err == nil {
				return true
			}
		}
	}
	return false
}

func configurationFilename(name string) bool {
	return !strings.HasPrefix(name, ".") && (strings.HasSuffix(name, ".tf") || strings.HasSuffix(name, ".tf.json"))
}

func terraformHint(diagnostics string) string {
	message := strings.ToLower(diagnostics)
	switch {
	case strings.Contains(message, "initialization required"),
		strings.Contains(message, "module not installed"),
		strings.Contains(message, "required plugins are not installed"),
		strings.Contains(message, "inconsistent dependency lock file"):
		return "Run terraform init in the project folder and retry."
	case strings.Contains(message, "no value for required variable"):
		return "Set the required Terraform input variables and retry."
	default:
		return ""
	}
}
