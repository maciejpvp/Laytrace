package app

import (
	"bytes"
	"encoding/json/jsontext"
	"errors"
	"io"

	"golang.org/x/net/html"

	"laytrace/internal/diagram"
	"laytrace/internal/fileio"
	"laytrace/internal/render"
)

func readDiagram(input, output string, report bool) (*diagram.Document, error) {
	if _, err := inspectOutput(output); err != nil {
		return nil, err
	}
	f, err := openReportInput(input, "diagram input", output)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if !report {
		return diagram.Read(f, render.DiagramIcons())
	}
	data, err := embeddedDiagram(f)
	if err != nil {
		return nil, err
	}
	return diagram.Read(bytes.NewReader(data), render.DiagramIcons())
}

// Read only the authored JSON. The input page and its viewer are untrusted.
func embeddedDiagram(r io.Reader) ([]byte, error) {
	const maxReport = 16 << 20
	reader := &io.LimitedReader{R: r, N: maxReport + 1}
	z := html.NewTokenizer(reader)
	var data jsontext.Value
	for {
		switch z.Next() {
		case html.ErrorToken:
			if reader.N == 0 {
				return nil, errors.New("report exceeds 16 MiB")
			}
			if z.Err() != io.EOF {
				return nil, z.Err()
			}
			if data == nil {
				return nil, errors.New("unsupported report: expected HTML from laytrace diagram")
			}
			return data, nil
		case html.StartTagToken:
			tag := z.Token()
			if tag.Data != "script" {
				continue
			}
			var id, kind string
			for _, a := range tag.Attr {
				switch a.Key {
				case "id":
					id = a.Val
				case "type":
					kind = a.Val
				}
			}
			if id != "laytrace-diagram" {
				continue
			}
			if data != nil || kind != "application/json" || z.Next() != html.TextToken {
				return nil, errors.New("invalid or duplicate laytrace-diagram script")
			}
			// Text would replace invalid NUL bytes before JSON validation.
			data = bytes.Clone(z.Raw())
			// HTML escaping can expand each byte of a valid document up to sixfold.
			if len(data) > diagram.MaxBytes {
				if err := data.Format(); err != nil {
					return nil, err
				}
			}
			if z.Next() != html.EndTagToken {
				return nil, errors.New("unterminated laytrace-diagram script")
			}
		}
	}
}

func (a *App) Diagram(input, output string) ([]diagram.Identity, error) {
	doc, err := readDiagram(input, output, false)
	if err != nil {
		return nil, err
	}
	if err := fileio.WriteAtomic(output, func(w io.Writer) error { return render.Diagram(w, doc) }); err != nil {
		return nil, err
	}
	workflows := make([]diagram.Identity, 0, len(doc.Workflows))
	for _, w := range doc.Workflows {
		workflows = append(workflows, diagram.Identity{ID: w.ID, Name: w.Name})
	}
	return workflows, nil
}
