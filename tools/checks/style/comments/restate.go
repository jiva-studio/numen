package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"go/ast"
	"strings"
	"unicode"
)

//go:embed restate.json
var restateJSON []byte

// restateRules is restate.json, the one definition of the threshold, the stop words and the synonyms that
// check.mjs reads as well.
type restateRules struct {
	ThresholdPercent int                 `json:"thresholdPercent"`
	MinPrefixLength  int                 `json:"minPrefixLength"`
	StopWords        []string            `json:"stopWords"`
	Synonyms         map[string][]string `json:"synonyms"`
}

type restater struct {
	thresholdPercent int
	minPrefixLength  int
	stopWords        map[string]bool
	synonyms         map[string]string
}

func readRestater() (restater, error) {
	var read restateRules
	if err := json.Unmarshal(restateJSON, &read); err != nil {
		return restater{}, fmt.Errorf("restate.json: %w", err)
	}
	return restater{
		thresholdPercent: read.ThresholdPercent,
		minPrefixLength:  read.MinPrefixLength,
		stopWords:        toSet(read.StopWords),
		synonyms:         invertSynonyms(read.Synonyms),
	}, nil
}

func invertSynonyms(groups map[string][]string) map[string]string {
	// So that `GetPlugin finds no plugin` and `SetVault stores the vault` are read as what they say.
	inverted := map[string]string{}
	for canonical, verbs := range groups {
		for _, verb := range verbs {
			inverted[verb] = canonical
		}
	}
	return inverted
}

func toSet(words []string) map[string]bool {
	set := map[string]bool{}
	for _, word := range words {
		set[word] = true
	}
	return set
}

func splitWords(text string) []string {
	var words []string
	var current []rune
	flush := func() {
		if len(current) > 0 {
			words = append(words, strings.ToLower(string(current)))
			current = nil
		}
	}
	runes := []rune(text)
	for i, r := range runes {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			flush()
			continue
		}
		if unicode.IsUpper(r) && len(current) > 0 {
			previousLower := unicode.IsLower(runes[i-1]) || unicode.IsDigit(runes[i-1])
			acronymEnds := unicode.IsUpper(runes[i-1]) && i+1 < len(runes) && unicode.IsLower(runes[i+1])
			if previousLower || acronymEnds {
				flush()
			}
		}
		current = append(current, r)
	}
	flush()
	return words
}

func hasEsSuffix(word string) bool {
	for _, suffix := range [...]string{"sses", "xes", "ches", "shes"} {
		if strings.HasSuffix(word, suffix) {
			return true
		}
	}
	return false
}

func (r restater) getStem(word string) string {
	// The form a name and a sentence share: no plural or third-person ending, and one word for the verbs that mean the same operation.
	switch {
	case strings.HasSuffix(word, "ies") && len(word) > 4:
		word = word[:len(word)-3] + "y"
	case len(word) > 4 && hasEsSuffix(word):
		word = word[:len(word)-2]
	case len(word) > 3 && strings.HasSuffix(word, "s") && !strings.HasSuffix(word, "ss") && !strings.HasSuffix(word, "us"):
		word = word[:len(word)-1]
	}
	if canonical, ok := r.synonyms[word]; ok {
		return canonical
	}
	return word
}

func (r restater) isSameWord(commentWord, nameWord string) bool {
	// One word is the start of the other (`window` and the package name `windowsession`) when both have `minPrefixLength` letters or more.
	if commentWord == nameWord {
		return true
	}
	if len(commentWord) < r.minPrefixLength || len(nameWord) < r.minPrefixLength {
		return false
	}
	return strings.HasPrefix(nameWord, commentWord) || strings.HasPrefix(commentWord, nameWord)
}

func (r restater) countRestatement(comment string, names []string) (matched, total int) {
	nameWords := map[string]bool{}
	for _, name := range names {
		for _, word := range splitWords(name) {
			nameWords[r.getStem(word)] = true
		}
	}
	for _, word := range splitWords(comment) {
		if r.stopWords[word] {
			continue
		}
		total++
		stemmed := r.getStem(word)
		for name := range nameWords {
			if r.isSameWord(stemmed, name) {
				matched++
				break
			}
		}
	}
	return matched, total
}

func (r restater) isRestating(comment string, names []string) (matched, total int, ok bool) {
	matched, total = r.countRestatement(comment, names)
	return matched, total, total > 0 && matched*100 >= r.thresholdPercent*total
}

func listTypeNames(expr ast.Expr) []string {
	var names []string
	if expr == nil {
		return nil
	}
	ast.Inspect(expr, func(n ast.Node) bool {
		if ident, ok := n.(*ast.Ident); ok {
			names = append(names, ident.Name)
		}
		return true
	})
	return names
}

func listSignatureNames(pkg string, decl *ast.FuncDecl) []string {
	names := []string{pkg, decl.Name.Name}
	add := func(fields *ast.FieldList) {
		if fields == nil {
			return
		}
		for _, field := range fields.List {
			for _, name := range field.Names {
				names = append(names, name.Name)
			}
			names = append(names, listTypeNames(field.Type)...)
		}
	}
	add(decl.Recv)
	add(decl.Type.Params)
	add(decl.Type.Results)
	return names
}

func stripComment(group *ast.CommentGroup) string {
	var lines []string
	for _, c := range group.List {
		text := c.Text
		switch {
		case strings.HasPrefix(text, "//"):
			text = strings.TrimPrefix(text, "//")
		case strings.HasPrefix(text, "/*"):
			text = strings.TrimSuffix(strings.TrimPrefix(text, "/*"), "*/")
		}
		lines = append(lines, text)
	}
	return strings.Join(lines, "\n")
}
