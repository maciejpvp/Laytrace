package diagram

import (
	"fmt"
	"unicode/utf8"
)

type Section struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

type Notes struct {
	Description string            `json:"description,omitempty"`
	Source      *string           `json:"source,omitempty"`
	Code        string            `json:"code,omitempty"`
	Errors      map[string]string `json:"errors,omitzero"`
	Sections    []Section         `json:"sections,omitempty"`
}

type Contract struct {
	Notes
	Input  any `json:"input,omitempty"`
	Output any `json:"output,omitempty"`
}

type Function struct {
	Identity
	Contract
}

type Details struct {
	Notes
	Protocol       string  `json:"protocol,omitempty"`
	Method         string  `json:"method,omitempty"`
	Endpoint       string  `json:"endpoint,omitempty"`
	TargetFunction *string `json:"targetFunction,omitempty"`
	Authentication string  `json:"authentication,omitempty"`
	Mode           *string `json:"mode,omitempty"`
	Request        any     `json:"request,omitempty"`
	Response       any     `json:"response,omitempty"`
}

func checkFields[T any](path string, fields map[string]T) error {
	if len(fields) > 64 {
		return fmt.Errorf("%s: maximum 64 fields", path)
	}
	for key, item := range fields {
		value, _ := any(item).(string)
		if !required(key, 96) || !required(value, 500) {
			return fmt.Errorf("%s: expected nonblank keys up to 96 and values up to 500 characters", path)
		}
	}
	return nil
}

// A named type or a flat field-to-type map keeps contracts small.
func checkShape(path string, value any) error {
	switch v := value.(type) {
	case nil:
		return nil
	case string:
		if required(v, 500) {
			return nil
		}
	case map[string]any:
		if len(v) > 0 {
			return checkFields(path, v)
		}
	}
	return fmt.Errorf("%s: expected a type name up to 500 characters or a nonempty field map", path)
}

func (n Notes) validate(path string) error {
	if utf8.RuneCountInString(n.Description) > 1000 {
		return fmt.Errorf("%s.description: maximum 1000 characters", path)
	}
	if n.Source != nil && utf8.RuneCountInString(*n.Source) > 500 {
		return fmt.Errorf("%s.source: maximum 500 characters", path)
	}
	if utf8.RuneCountInString(n.Code) > 4000 {
		return fmt.Errorf("%s.code: maximum 4000 characters", path)
	}
	if len(n.Sections) > 16 {
		return fmt.Errorf("%s.sections: maximum 16 sections", path)
	}
	for i, s := range n.Sections {
		if !required(s.Title, 96) || !required(s.Text, 2000) {
			return fmt.Errorf("%s.sections[%d]: expected title up to 96 and text up to 2000 characters", path, i)
		}
	}
	return checkFields(path+".errors", n.Errors)
}

func (c Contract) validate(path string) error {
	if err := c.Notes.validate(path); err != nil {
		return err
	}
	if err := checkShape(path+".input", c.Input); err != nil {
		return err
	}
	return checkShape(path+".output", c.Output)
}

func (d Details) validate(path string, functions map[string]bool) error {
	if d.TargetFunction != nil && !functions[*d.TargetFunction] {
		return fmt.Errorf("%s.targetFunction: expected a function on the destination component", path)
	}
	if d.Mode != nil && *d.Mode != "sync" && *d.Mode != "async" {
		return fmt.Errorf("%s.mode: expected sync or async", path)
	}
	for key, value := range map[string]string{"protocol": d.Protocol, "method": d.Method, "endpoint": d.Endpoint, "authentication": d.Authentication} {
		if utf8.RuneCountInString(value) > 500 {
			return fmt.Errorf("%s.%s: maximum 500 characters", path, key)
		}
	}
	if err := d.Notes.validate(path); err != nil {
		return err
	}
	if err := checkShape(path+".request", d.Request); err != nil {
		return err
	}
	return checkShape(path+".response", d.Response)
}

func (n Node) validate(path string, functions map[string]bool) error {
	if err := n.Contract.validate(path); err != nil {
		return err
	}
	if len(n.Responsibilities) > 32 {
		return fmt.Errorf("%s.responsibilities: maximum 32 entries", path)
	}
	for i, text := range n.Responsibilities {
		if !required(text, 500) {
			return fmt.Errorf("%s.responsibilities[%d]: expected text up to 500 characters", path, i)
		}
	}
	if err := checkFields(path+".configuration", n.Configuration); err != nil {
		return err
	}
	if len(n.Functions) > 64 {
		return fmt.Errorf("%s.functions: maximum 64 functions", path)
	}
	for i, f := range n.Functions {
		p := fmt.Sprintf("%s.functions[%d]", path, i)
		if err := f.check(p, functions); err != nil {
			return err
		}
		if err := f.Contract.validate(p); err != nil {
			return err
		}
	}
	if len(n.Endpoints) > 64 {
		return fmt.Errorf("%s.endpoints: maximum 64 endpoints", path)
	}
	for i, d := range n.Endpoints {
		p := fmt.Sprintf("%s.endpoints[%d]", path, i)
		if err := d.checkChange(p); err != nil {
			return err
		}
		if !required(d.Endpoint, 500) {
			return fmt.Errorf("%s.endpoint: expected a nonblank endpoint up to 500 characters", p)
		}
		if err := d.validate(p, functions); err != nil {
			return err
		}
	}
	return nil
}
