package terraform

import (
	"bufio"
	"errors"
	"io"
	"regexp"
	"strconv"
	"strings"
)

var dependencyEdge = regexp.MustCompile(`^\s*("(?:[^"\\]|\\.)*")\s*->\s*("(?:[^"\\]|\\.)*")`)

// readLocalDependencies reads the local-value links from Terraform's detailed
// plan graph. Other expressions can be resolved from the plan JSON.
func readLocalDependencies(reader io.Reader) (map[string][]string, error) {
	invalidGraph := errors.New("expected a Terraform dependency graph from terraform graph -type=plan -plan=FILE")
	scanner := bufio.NewScanner(reader)
	if !scanner.Scan() || strings.TrimSpace(scanner.Text()) != "digraph {" {
		return nil, invalidGraph
	}
	locals := map[string][]string{}
	last := ""
	for scanner.Scan() {
		line := scanner.Text()
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			last = trimmed
		}
		match := dependencyEdge.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		from, err := strconv.Unquote(match[1])
		if err != nil {
			return nil, invalidGraph
		}
		to, err := strconv.Unquote(match[2])
		if err != nil {
			return nil, invalidGraph
		}
		from = strings.TrimPrefix(from, "[root] ")
		to = strings.TrimPrefix(to, "[root] ")
		target, closedModule := strings.CutSuffix(to, " (close)")
		target = strings.TrimSuffix(target, " (expand)")
		targetParts := splitAddress(target)
		if localAddress(targetParts) {
			key := joinAddress(targetParts, false)
			if _, exists := locals[key]; !exists {
				locals[key] = nil
			}
		}
		sourceParts := splitAddress(strings.TrimSuffix(from, " (expand)"))
		if !localAddress(sourceParts) {
			continue
		}
		key := joinAddress(sourceParts, false)
		if _, exists := locals[key]; !exists {
			locals[key] = nil
		}
		scope := moduleParts(sourceParts)
		if len(targetParts) <= len(scope) || joinAddress(targetParts[:len(scope)], false) != joinAddress(scope, false) {
			continue
		}
		relative := targetParts[len(scope):]
		if relative[0].name == "module" {
			switch {
			case len(relative) == 4 && relative[2].name == "output":
				relative = []addressPart{relative[0], relative[1], relative[3]}
			case len(relative) == 2 && closedModule:
			default:
				// Module expansion orders evaluation of the local value itself.
				continue
			}
		}
		locals[key] = append(locals[key], joinAddress(relative, true))
	}
	if scanner.Err() != nil || last != "}" {
		return nil, invalidGraph
	}
	return locals, nil
}

func localAddress(parts []addressPart) bool {
	local := parts[len(moduleParts(parts)):]
	return len(local) == 2 && local[0].name == "local"
}
