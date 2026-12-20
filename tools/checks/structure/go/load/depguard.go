package load

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/OpenPeeDeeP/depguard/v2"
	"golang.org/x/tools/go/analysis"
	"gopkg.in/yaml.v3"
)

// ReadDepguardSettings reads the depguard rules of a golangci configuration as golangci-lint hands them to depguard.
func ReadDepguardSettings(path string) (depguard.LinterSettings, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var config struct {
		Linters struct {
			Settings struct {
				Depguard struct {
					Rules map[string]struct {
						ListMode string   `yaml:"list-mode"`
						Files    []string `yaml:"files"`
						Allow    []string `yaml:"allow"`
						Deny     []struct {
							Pkg  string `yaml:"pkg"`
							Desc string `yaml:"desc"`
						} `yaml:"deny"`
					} `yaml:"rules"`
				} `yaml:"depguard"`
			} `yaml:"settings"`
		} `yaml:"linters"`
	}
	if err := yaml.Unmarshal(raw, &config); err != nil {
		return nil, err
	}
	settings := depguard.LinterSettings{}
	for name, rule := range config.Linters.Settings.Depguard.Rules {
		deny := map[string]string{}
		for _, one := range rule.Deny {
			deny[one.Pkg] = one.Desc
		}
		settings[name] = &depguard.List{ListMode: rule.ListMode, Files: rule.Files, Allow: rule.Allow, Deny: deny}
	}
	return settings, nil
}

// ListDepguardRefusals runs depguard with the settings over a file at path that imports the packages, and returns
// each refusal as "<rule> <import>", sorted.
func ListDepguardRefusals(settings depguard.LinterSettings, path string, imports []string) ([]string, error) {
	analyzer, err := depguard.NewAnalyzer(&settings)
	if err != nil {
		return nil, err
	}
	var source strings.Builder
	source.WriteString("package probe\n\nimport (\n")
	for _, one := range imports {
		source.WriteString("\t_ " + strconv.Quote(one) + "\n")
	}
	source.WriteString(")\n")
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, source.String(), parser.ImportsOnly)
	if err != nil {
		return nil, err
	}
	var found []string
	pass := &analysis.Pass{Analyzer: analyzer, Fset: fset, Files: []*ast.File{file}, Report: func(diagnostic analysis.Diagnostic) {
		found = append(found, readRefusal(diagnostic.Message))
	}}
	if _, err := analyzer.Run(pass); err != nil {
		return nil, err
	}
	slices.Sort(found)
	return found, nil
}

// readRefusal turns "import 'x' is not allowed from list 'rule': why" into "rule x".
func readRefusal(message string) string {
	imported, rest, _ := strings.Cut(strings.TrimPrefix(message, "import '"), "' is not allowed from list '")
	rule, _, _ := strings.Cut(rest, "'")
	return rule + " " + imported
}
