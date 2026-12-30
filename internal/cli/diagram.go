package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"laytrace/internal/app"
	"laytrace/internal/render"
)

const diagramUsage = "laytrace diagram FILE.json -o FILE.html | laytrace diagram --list-icons"
const snapshotUsage = "laytrace snapshot FILE.html -o FILE.png [--workflow ID | --view SELECTOR] [--size WIDTHxHEIGHT] [--theme light|dark]"

func (c *CLI) diagram(command string, args []string) error {
	flags := newFlagSet(command)
	var input, output string
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		input, args = args[0], args[1:]
	}
	flags.StringVar(&output, "o", "", "destination file")
	flags.StringVar(&output, "output", "", "destination file")
	usage := diagramUsage
	var list bool
	var options app.SnapshotOptions
	if command == "diagram" {
		flags.BoolVar(&list, "list-icons", false, "list supported icon IDs")
	} else {
		usage = snapshotUsage
		flags.Func("view", "view:id, workflow:id, component:path or group:view/id", func(value string) error {
			if value == "" || options.View != "" || options.Workflow != "" {
				return errors.New("expected one selector")
			}
			options.View = value
			return nil
		})
		flags.Func("workflow", "workflow ID", func(id string) error {
			if id == "" || options.View != "" || options.Workflow != "" {
				return errors.New("empty workflow")
			}
			options.Workflow = id
			return nil
		})
		flags.StringVar(&options.Theme, "theme", "dark", "light or dark")
		flags.Func("size", "PNG dimensions", func(size string) error {
			if size == "" {
				return errors.New("empty size")
			}
			options.Size = size
			return nil
		})
	}
	err := flags.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(c.stdout, "Usage: "+usage)
		return nil
	}
	if err != nil {
		return errors.New("invalid flags; use --help")
	}
	if input == "" && flags.NArg() == 1 {
		input = flags.Arg(0)
	} else if flags.NArg() != 0 {
		return errors.New("expected one input file")
	}
	enc := json.NewEncoder(c.stdout)
	if list && input == "" && output == "" {
		return enc.Encode(render.DiagramIcons())
	}
	if list || input == "" || output == "" {
		return errors.New("usage: " + usage)
	}
	if command == "diagram" {
		doc, err := c.app.Diagram(input, output)
		if err != nil {
			return err
		}
		workflows := make([]map[string]string, 0, len(doc.Workflows))
		for _, w := range doc.Workflows {
			workflows = append(workflows, map[string]string{"id": w.ID, "name": w.Name})
		}
		result := map[string]any{"output": output, "workflows": workflows}
		if doc.V2 != nil {
			result["selectors"] = doc.Selectors()
			result["defaultView"] = doc.V2.DefaultView
		}
		return enc.Encode(result)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	view, err := c.app.Snapshot(ctx, input, output, options)
	if err != nil {
		return err
	}
	return enc.Encode(map[string]string{"output": output, "view": view})
}
