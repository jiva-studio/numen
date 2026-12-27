package toolstest

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
)

var (
	narrativeWords = regexp.MustCompile(`(?i)\b(?:person|in front of|stand(?:s|ing)?|cut by|lights?|is called|you did not see|` +
		`hand this|say back|files it under|speak|hold(?:s|ing)?|reach(?:es|ing)?|carr(?:y|ies|ied|ying)|refus(?:e|es|ed|ing)|` +
		`lies inside|goes to|lit|tak(?:e|es|ing)\b[^.;]*\boff)\b`)
	lowerCamelCase = regexp.MustCompile(`^[a-z][a-zA-Z0-9]*$`)
	snakeCaseWord  = regexp.MustCompile(`[a-z][a-z0-9]*(?:_[a-z0-9]+)+`)
	sentenceBreak  = regexp.MustCompile(`[.!?]\s+\S|\n`)
)

// ToolLister lists the tools of a plugin, as *tools.Registry does.
type ToolLister interface {
	ListTools(ctx context.Context) (tools.ToolList, error)
}

// schemaTexts are the property names and the descriptions of a JSON schema and of the schemas inside it.
type schemaTexts struct {
	properties   []string
	descriptions []string
}

// CheckTexts fails the test for each text of the listed tools that breaks a rule for tool texts. A description of a
// tool or of its schemas and an instruction have no narrative word, and each snake_case word in them is the name of a
// listed tool. An instruction is one sentence, and a tool with instructions is named in one of them. A property of a
// schema has a lowerCamelCase name. A plugin without tools fails.
func CheckTexts(tb testing.TB, lister ToolLister) {
	tb.Helper()
	listing, err := lister.ListTools(tb.Context())
	if err != nil {
		tb.Errorf("list the tools: %v", err)
		return
	}
	if len(listing.Tools) == 0 {
		tb.Errorf("the plugin lists no tools")
	}
	names := make([]string, len(listing.Tools))
	for i, tool := range listing.Tools {
		names[i] = tool.Name
	}
	for _, tool := range listing.Tools {
		problems := findWordProblems("the description", tool.Description, names)
		problems = append(problems, findSchemaProblems(tool, names)...)
		problems = append(problems, findInstructionProblems(tool, names)...)
		for _, problem := range problems {
			tb.Errorf("%s: %s", tool.Name, problem)
		}
	}
}

func findSchemaProblems(tool *tools.ToolInfo, names []string) []string {
	var problems []string
	for _, raw := range [][]byte{tool.InputSchema, tool.OutputSchema} {
		if len(raw) == 0 {
			continue
		}
		var schema any
		if err := json.Unmarshal(raw, &schema); err != nil {
			problems = append(problems, fmt.Sprintf("a schema is not JSON: %v in %s", err, raw))
			continue
		}
		var texts schemaTexts
		texts.read(schema)
		for _, property := range texts.properties {
			if !lowerCamelCase.MatchString(property) {
				problems = append(problems, fmt.Sprintf("the property %q of a schema is not lowerCamelCase", property))
			}
		}
		for _, description := range texts.descriptions {
			problems = append(problems, findWordProblems("a description in a schema", description, names)...)
		}
	}
	return problems
}

func findInstructionProblems(tool *tools.ToolInfo, names []string) []string {
	var problems []string
	for _, sentence := range tool.Instructions {
		if strings.TrimSpace(sentence) != sentence || !strings.HasSuffix(sentence, ".") || sentenceBreak.MatchString(sentence) {
			problems = append(problems, fmt.Sprintf("an instruction is not one sentence: %q", sentence))
		}
		problems = append(problems, findWordProblems("an instruction", sentence, names)...)
	}
	ownName := regexp.MustCompile(`\b` + regexp.QuoteMeta(tool.Name) + `\b`)
	if len(tool.Instructions) > 0 && !slices.ContainsFunc(tool.Instructions, ownName.MatchString) {
		problems = append(problems, fmt.Sprintf("no instruction names the tool: %q", tool.Instructions))
	}
	return problems
}

func findWordProblems(place, text string, names []string) []string {
	var problems []string
	for _, words := range narrativeWords.FindAllString(text, -1) {
		problems = append(problems, fmt.Sprintf("%s has the narrative words %q: %q", place, words, text))
	}
	for _, word := range snakeCaseWord.FindAllString(text, -1) {
		if !slices.Contains(names, word) {
			problems = append(problems, fmt.Sprintf("%s names %s, which is no tool of the plugin: %q", place, word, text))
		}
	}
	return problems
}

func (s *schemaTexts) read(node any) {
	object, isObject := node.(map[string]any)
	if !isObject {
		return
	}
	if description, isText := object["description"].(string); isText {
		s.descriptions = append(s.descriptions, description)
	}
	if properties, hasProperties := object["properties"].(map[string]any); hasProperties {
		for name, property := range properties {
			s.properties = append(s.properties, name)
			s.read(property)
		}
	}
	for _, key := range []string{"items", "additionalProperties"} {
		s.read(object[key])
	}
	s.readGroups(object)
}

func (s *schemaTexts) readGroups(object map[string]any) {
	for _, key := range []string{"$defs", "definitions"} {
		if definitions, isObject := object[key].(map[string]any); isObject {
			for _, definition := range definitions {
				s.read(definition)
			}
		}
	}
	for _, key := range []string{"anyOf", "oneOf", "allOf"} {
		if variants, isList := object[key].([]any); isList {
			for _, variant := range variants {
				s.read(variant)
			}
		}
	}
}
