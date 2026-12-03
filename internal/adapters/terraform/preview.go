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
	"time"

	"laytrace/internal/adapters/preview"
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

func (Adapter) Preview(ctx context.Context, advance func(), inventory *cost.Inventory) (graph.Graph, error) {
	if inventory != nil {
		return graph.Graph{}, errors.New("Terraform plans do not support --costs")
	}
	if advance != nil {
		advance()
	}
	if !hasConfiguration() {
		return graph.Graph{}, errors.New("run preview from a Terraform project directory containing a .tf or .tf.json file")
	}
	terraform, err := exec.LookPath("terraform")
	if err != nil {
		return graph.Graph{}, errors.New("Terraform CLI not found on PATH. Install Terraform or make it available on PATH")
	}
	scratch, err := os.MkdirTemp("", "laytrace-terraform-")
	if err != nil {
		return graph.Graph{}, errors.New("cannot create temporary Terraform plan directory")
	}
	defer os.RemoveAll(scratch)

	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	planPath := filepath.Join(scratch, "tfplan")
	command := exec.CommandContext(ctx, terraform, "plan", "-input=false", "-no-color", "-detailed-exitcode", "-out="+planPath)
	command.WaitDelay = 2 * time.Second
	// Provider output and the saved plan can contain plaintext secrets.
	var diagnostics preview.Tail
	command.Stderr = &diagnostics
	if advance != nil {
		advance()
	}
	var exit *exec.ExitError
	if err := command.Run(); err != nil && (ctx.Err() != nil || !errors.As(err, &exit) || exit.ExitCode() != 2) {
		return graph.Graph{}, preview.CommandError(ctx, err, "Terraform plan",
			"Run terraform plan in the project folder to check its diagnostics.", terraformHint(string(diagnostics)))
	}
	if _, err := fileio.StatRegular(planPath); err != nil {
		return graph.Graph{}, errors.New("Terraform did not write a saved plan")
	}

	result, err := os.CreateTemp(scratch, "plan-*.json")
	if err != nil {
		return graph.Graph{}, errors.New("cannot create temporary Terraform plan JSON")
	}
	defer result.Close()
	if advance != nil {
		advance()
	}
	command = exec.CommandContext(ctx, terraform, "show", "-json", planPath)
	command.WaitDelay = 2 * time.Second
	command.Stdout = result
	if err := command.Run(); err != nil {
		return graph.Graph{}, preview.CommandError(ctx, err, "Terraform show",
			"Check that the Terraform workspace and its provider plugins are initialized.", "")
	}
	if _, err := result.Seek(0, io.SeekStart); err != nil {
		return graph.Graph{}, errors.New("cannot read temporary Terraform plan JSON")
	}
	command = exec.CommandContext(ctx, terraform, "graph", "-type=plan", "-plan="+planPath)
	command.WaitDelay = 2 * time.Second
	dependencies, err := command.Output()
	if err != nil {
		return graph.Graph{}, preview.CommandError(ctx, err, "Terraform graph",
			"Check that the Terraform workspace and its provider plugins are initialized.", "")
	}
	g, err := readPlan(result, bytes.NewReader(dependencies), readPreviewSources("."))
	if err != nil {
		return graph.Graph{}, fmt.Errorf("cannot read Terraform preview result: %w", err)
	}
	return g, nil
}

func hasConfiguration() bool {
	entries, err := os.ReadDir(".")
	if err != nil {
		return false
	}
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, ".") && (strings.HasSuffix(name, ".tf") || strings.HasSuffix(name, ".tf.json")) {
			if _, err := fileio.StatRegular(name); err == nil {
				return true
			}
		}
	}
	return false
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
