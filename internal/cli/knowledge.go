package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"

	"laytrace/internal/diagram/knowledge"
)

const knowledgeUsage = "laytrace knowledge status | consent --decision yes|no | check [--candidate FILE] | publish --candidate FILE --revision DIGEST [--root DIR]\nPublish requires the revision from check --candidate FILE for the same content."

func (c *CLI) knowledge(args []string) error {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprintln(c.stdout, "Usage: "+knowledgeUsage)
		return nil
	}
	flags := newFlagSet("knowledge")
	root := flags.String("root", "", "project directory")
	var decision, candidate, revision string
	switch args[0] {
	case "status":
	case "check", "publish":
		flags.StringVar(&candidate, "candidate", "", "validated definition")
		if args[0] == "publish" {
			flags.StringVar(&revision, "revision", "", "revision from knowledge check --candidate FILE")
		}
	case "consent":
		flags.StringVar(&decision, "decision", "", "yes or no")
	default:
		return errors.New("usage: " + knowledgeUsage)
	}
	err := flags.Parse(args[1:])
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(c.stdout, "Usage: "+knowledgeUsage)
		return nil
	}
	if err != nil || flags.NArg() != 0 {
		return errors.New("usage: " + knowledgeUsage)
	}
	project, err := knowledge.Status(*root)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(c.stdout)
	switch args[0] {
	case "publish":
		if candidate == "" || revision == "" {
			return errors.New("usage: " + knowledgeUsage)
		}
		result, err := project.Publish(candidate, revision)
		if err == nil || len(result.Conflicts) > 0 {
			if encodeErr := enc.Encode(result); encodeErr != nil {
				return encodeErr
			}
		}
		return err
	case "check":
		review, err := project.Check(candidate)
		if err != nil {
			return err
		}
		return enc.Encode(review)
	case "consent":
		if err := project.Consent(decision); err != nil {
			return err
		}
	}
	return enc.Encode(project)
}
