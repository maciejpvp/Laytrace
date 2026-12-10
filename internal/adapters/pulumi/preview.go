package pulumi

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"laytrace/internal/adapter"
	"laytrace/internal/cost"
	"laytrace/internal/fileio"
	"laytrace/internal/graph"
)

func (a Adapter) WithPreviewProjects(projects []adapter.PreviewProject) adapter.Provider {
	a.projects = slices.Clone(projects)
	return a
}

func (a Adapter) PreviewStages(_ bool) []string {
	stages := []string{"Checking the Pulumi project and CLI"}
	if len(a.projects) == 0 {
		stages = append(stages, "Running Pulumi preview for the selected stack")
	}
	for _, project := range a.projects {
		stages = append(stages, fmt.Sprintf("Running Pulumi preview for %q", project.Stack))
	}
	return append(stages, "Reading Pulumi preview JSON and building the resource graph")
}

func checkProjectDirectory(directory string) error {
	if _, err := fileio.StatRegular(filepath.Join(directory, "Pulumi.yaml")); err == nil {
		return nil
	}
	if _, err := fileio.StatRegular(filepath.Join(directory, "Pulumi.yml")); err == nil {
		return nil
	}
	return errors.New("run preview from a Pulumi project directory containing Pulumi.yaml or Pulumi.yml")
}

func (a Adapter) previewProjects() ([]adapter.PreviewProject, error) {
	if len(a.projects) == 0 {
		return []adapter.PreviewProject{{}}, checkProjectDirectory("")
	}
	seen := map[string]bool{}
	projects := slices.Clone(a.projects)
	for i, project := range projects {
		identity, ok := ParseStackIdentity(project.Stack)
		if !ok || strings.ContainsFunc(project.Stack, unicode.IsSpace) || strings.ContainsFunc(project.Stack, unicode.IsControl) {
			return nil, errors.New("--project stack names must use ORG/PROJECT/STACK")
		}
		if seen[identity] {
			return nil, fmt.Errorf("duplicate Pulumi project/stack %q", identity)
		}
		seen[identity] = true
		if project.Directory == "" {
			return nil, errors.New("--project directory must not be empty")
		}
		directory, err := filepath.Abs(project.Directory)
		if err != nil {
			return nil, fmt.Errorf("cannot resolve Pulumi project directory for %q", project.Stack)
		}
		if err := checkProjectDirectory(directory); err != nil {
			return nil, fmt.Errorf("stack %q in %q: %w", project.Stack, project.Directory, err)
		}
		projects[i].Directory = directory
	}
	return projects, nil
}

// Preview builds one graph from all requested Pulumi previews.
func (a Adapter) Preview(ctx context.Context, advance func(), inventory *cost.Inventory) (graph.Graph, error) {
	adapter.Advance(advance)
	projects, err := a.previewProjects()
	if err != nil {
		return graph.Graph{}, err
	}
	pulumiPath, err := exec.LookPath("pulumi")
	if err != nil {
		return graph.Graph{}, errors.New("Pulumi CLI not found on PATH. Install Pulumi or make it available on PATH")
	}
	sources := make([]Source, 0, len(projects))
	withTagOutputs := a.changeRules.TargetsField("aws:", "tagsAll")
	for _, project := range projects {
		result, cleanup, err := fileio.CreateScratch("laytrace-preview-*.json")
		if err != nil {
			return graph.Graph{}, errors.New("cannot create temporary preview")
		}
		defer cleanup()
		source := Source{Reader: result, Stack: project.Stack}
		var eventLog *os.File
		if withTagOutputs {
			log, cleanupLog, err := fileio.CreateScratch("laytrace-pulumi-events-*.jsonl")
			if err != nil {
				return graph.Graph{}, errors.New("cannot create temporary Pulumi event log")
			}
			defer cleanupLog()
			eventLog = log
		}
		adapter.Advance(advance)
		if err := runPreview(ctx, pulumiPath, project, len(projects) > 1, result, eventLog); err != nil {
			return graph.Graph{}, err
		}
		if eventLog != nil {
			source.tags = readPreviewTagOutputs(eventLog)
		}
		sources = append(sources, source)
	}
	adapter.Advance(advance)
	g, err := a.readSources(inventory, sources...)
	if err != nil {
		return graph.Graph{}, fmt.Errorf("cannot read Pulumi preview result: %w", err)
	}
	if g.ChangeRules != nil {
		for _, project := range projects {
			if project.Stack != "" {
				g.ChangeRules.Evaluated = append(g.ChangeRules.Evaluated, project.Stack)
			}
		}
	}
	return g, nil
}

func runPreview(ctx context.Context, pulumiPath string, project adapter.PreviewProject, includeReads bool, result, eventLog *os.File) error {
	ctx, cancel := context.WithTimeout(ctx, adapter.PreviewTimeout)
	defer cancel()
	args := []string{"preview", "--json", "--show-sames", "--non-interactive"}
	action := "Pulumi preview"
	if project.Stack != "" {
		args = append(args, "--stack="+project.Stack)
		action = fmt.Sprintf("Pulumi preview for %q", project.Stack)
	}
	if includeReads {
		args = append(args, "--show-reads")
	}
	args = append(args, "--refresh=true", "--show-replacement-steps")
	if eventLog != nil {
		args = append(args, "--event-log", eventLog.Name())
	}
	command := adapter.CommandContext(ctx, pulumiPath, args...)
	command.Dir = project.Directory
	command.Env = append(command.Environ(), "PULUMI_ENABLE_STREAMING_JSON_PREVIEW=false")
	if eventLog != nil {
		command.Env = append(command.Env, "PULUMI_DEBUG_COMMANDS=true")
	}
	command.Stdout = result
	// Pulumi diagnostics may contain secrets; do not forward them to logs.
	var diagnostics adapter.Tail
	command.Stderr = &diagnostics
	if err := command.Run(); err != nil {
		return adapter.CommandError(ctx, err, action,
			"Run pulumi preview in the project folder to check login, stack selection, and project dependencies.",
			pulumiHint(string(diagnostics)))
	}
	if _, err := result.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("%s: cannot read temporary preview", action)
	}
	return nil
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
