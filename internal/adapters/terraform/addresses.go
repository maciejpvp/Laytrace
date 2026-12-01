package terraform

import (
	"regexp"
	"strings"
)

type addressPart struct{ name, key string }

func (p addressPart) String() string { return p.name + p.key }

// Keep quoted instance keys intact when they contain dots, brackets or escapes.
var addressSegment = regexp.MustCompile(`^([\pL\pN\pM\p{Pc}-]+)(\[(?:[0-9]+|"(?:[^"\\]|\\.)*")\])?`)

func splitAddress(address string) []addressPart {
	var parts []addressPart
	for {
		match := addressSegment.FindStringSubmatch(address)
		if match == nil {
			return nil
		}
		parts = append(parts, addressPart{match[1], match[2]})
		address = address[len(match[0]):]
		if address == "" {
			return parts
		}
		if !strings.HasPrefix(address, ".") {
			return nil
		}
		address = address[1:]
	}
}

func moduleParts(parts []addressPart) []addressPart {
	end := 0
	for end+1 < len(parts) && parts[end] == (addressPart{name: "module"}) {
		end += 2
	}
	return parts[:end]
}

func joinAddress(parts []addressPart, keys bool) string {
	var address strings.Builder
	for i, part := range parts {
		if i > 0 {
			address.WriteByte('.')
		}
		address.WriteString(part.name)
		if keys {
			address.WriteString(part.key)
		}
	}
	return address.String()
}
