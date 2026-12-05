package cli

import (
	"encoding/json"
	"errors"
	"path/filepath"

	"laytrace/internal/adapters/terraform"
)

func (c *CLI) terraformRoots(args []string) error {
	directories := make([]string, 0, len(args))
	for _, path := range args {
		absolute, err := filepath.Abs(path)
		if err == nil {
			absolute, err = filepath.EvalSymlinks(absolute)
		}
		if err != nil {
			return errors.New("cannot resolve a Terraform directory")
		}
		directories = append(directories, absolute)
	}
	roots, err := terraform.RootDirectories(directories)
	if err != nil {
		return errors.New("cannot read a Terraform directory")
	}
	return json.NewEncoder(c.stdout).Encode(roots)
}
