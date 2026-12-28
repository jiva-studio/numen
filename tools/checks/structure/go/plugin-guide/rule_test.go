package pluginguide

import (
	"slices"
	"strings"
)

const (
	fieldPrefix = "- **`"
	pointPrefix = "  - `"
)

func listQuotedNames(text string) []string {
	var names []string
	for {
		_, rest, isOpen := strings.Cut(text, "`")
		name, after, isClosed := strings.Cut(rest, "`")
		if !isOpen || !isClosed {
			return names
		}
		names = append(names, name)
		text = after
	}
}

func getFieldLines(guide, field string) (text string, below []string) {
	lines := strings.Split(guide, "\n")
	for i, line := range lines {
		if after, isField := strings.CutPrefix(line, fieldPrefix+field+"`**"); isField {
			return after, lines[i+1:]
		}
	}
	return "", nil
}

func readFieldNames(guide, field, end string) []string {
	text, _ := getFieldLines(guide, field)
	if end != "" {
		text, _, _ = strings.Cut(text, end)
	}
	return listQuotedNames(text)
}

func readFieldPoints(guide, field string) []string {
	var names []string
	_, below := getFieldLines(guide, field)
	for _, line := range below {
		if strings.HasPrefix(line, fieldPrefix) || strings.HasPrefix(line, "## ") {
			return names
		}
		if quoted := listQuotedNames(line); strings.HasPrefix(line, pointPrefix) && len(quoted) > 0 {
			names = append(names, quoted[0])
		}
	}
	return names
}

func getNameDifferences(documented, accepted []string) []string {
	var differences []string
	for _, name := range documented {
		if !slices.Contains(accepted, name) {
			differences = append(differences, "the guide lists "+name+", which the manifest reader refuses")
		}
	}
	for _, name := range accepted {
		if !slices.Contains(documented, name) {
			differences = append(differences, "the guide omits "+name)
		}
	}
	return differences
}
