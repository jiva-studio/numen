package markdown

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func spanOf(t *testing.T, front, key string) (int, string, bool) {
	t.Helper()
	d, err := Open([]byte("---\n" + front + "---\nbody\n"))
	if err != nil {
		t.Fatalf("opening %q: %v", front, err)
	}
	node, err := d.front.readMapping()
	if err != nil || node == nil {
		t.Fatalf("reading %q: %v", front, err)
	}
	value := valueOf(node, key)
	if value == nil {
		t.Fatalf("%q holds no %s", front, key)
	}
	start, end, ok := d.front.findScalarSpan(value)
	if !ok {
		return 0, "", false
	}
	return start, string(d.front.text[start:end]), true
}

// The parser counts a column in characters, and the span it addresses is bytes.
// A value standing after Cyrillic, Greek or Chinese on its line is the same
// token as one standing after Latin.
func TestAScalarSpanIsTheValueAndNothingBeforeIt(t *testing.T) {
	for name, one := range map[string]struct{ front, key, want string }{
		"latin":                {"road: Ferns\n", "road", "Ferns"},
		"cyrillic key":         {"тропа: Ferns\n", "тропа", "Ferns"},
		"greek key":            {"μονοπάτι: Ferns\n", "μονοπάτι", "Ferns"},
		"chinese key":          {"小径: Ferns\n", "小径", "Ferns"},
		"cyrillic value":       {"тропа: Папоротники\n", "тропа", "Папоротники"},
		"quoted after latin":   {"road: \"Ferns\"\n", "road", "\"Ferns\""},
		"quoted after greek":   {"μονοπάτι: \"Ferns\"\n", "μονοπάτι", "\"Ferns\""},
		"quoted after chinese": {"小径: 'Ferns'\n", "小径", "'Ferns'"},
		"quoted mixed script":  {"тропа μονοπάτι 小径: \"Папоротники\"\n", "тропа μονοπάτι 小径", "\"Папоротники\""},
		// The key holds the letter the value is, so a span landing short of the
		// value reads back as the value.
		"a letter of the key repeats the value": {"ё中a: a\n", "ё中a", "a"},
	} {
		t.Run(name, func(t *testing.T) {
			start, got, ok := spanOf(t, one.front, one.key)
			if !ok {
				t.Fatalf("%q has no span for %s", one.front, one.key)
			}
			if lastIdx := strings.LastIndex(one.front, one.want); start != lastIdx {
				t.Errorf("the span of %s in %q opens at %d, want %d", one.key, one.front, start, lastIdx)
			}
			if got != one.want {
				t.Errorf("the span of %s in %q is %q, want %q", one.key, one.front, got, one.want)
			}
		})
	}
}

func TestFindScalarSpanRejectsANodeThatDoesNotMatchTheText(t *testing.T) {
	front := &yamlBlock{text: []byte("\"actual\"\n")}
	for name, node := range map[string]*yaml.Node{
		"a mapping":       {Kind: yaml.MappingNode, Style: yaml.DoubleQuotedStyle, Line: 1, Column: 1, Value: "actual"},
		"a literal block": {Kind: yaml.ScalarNode, Style: yaml.LiteralStyle, Line: 1, Column: 1},
		"another value":   {Kind: yaml.ScalarNode, Style: yaml.DoubleQuotedStyle, Line: 1, Column: 1, Value: "mismatch"},
	} {
		t.Run(name, func(t *testing.T) {
			if start, end, ok := front.findScalarSpan(node); start != 0 || end != 0 || ok {
				t.Errorf("findScalarSpan = (%d, %d, %v), want (0, 0, false)", start, end, ok)
			}
		})
	}
}

func TestReadScalarStartRejectsAPositionOutsideTheText(t *testing.T) {
	for name, c := range map[string]struct {
		text string
		node *yaml.Node
	}{
		"a sequence":            {"\"actual\"\n", &yaml.Node{Kind: yaml.SequenceNode}},
		"line 0":                {"\"actual\"\n", &yaml.Node{Kind: yaml.ScalarNode, Line: 0, Column: 1}},
		"a line after the last": {"\"actual\"\n", &yaml.Node{Kind: yaml.ScalarNode, Line: 2, Column: 1}},
		"column 0":              {"\"actual\"\n", &yaml.Node{Kind: yaml.ScalarNode, Line: 1, Column: 0}},
		"a column past the end": {"abc", &yaml.Node{Kind: yaml.ScalarNode, Line: 1, Column: 10}},
	} {
		t.Run(name, func(t *testing.T) {
			front := &yamlBlock{text: []byte(c.text)}
			if pos, ok := front.readScalarStart(c.node); pos != 0 || ok {
				t.Errorf("readScalarStart = (%d, %v), want (0, false)", pos, ok)
			}
		})
	}
}

func TestReadScalarStartReadsTheFirstByte(t *testing.T) {
	front := &yamlBlock{text: []byte("\"actual\"\n")}
	if pos, ok := front.readScalarStart(&yaml.Node{Kind: yaml.ScalarNode, Line: 1, Column: 1}); !ok || pos != 0 {
		t.Errorf("readScalarStart(1, 1) = (%d, %v), want (0, true)", pos, ok)
	}
}

func TestFindScalarEndMatchesAPlainValueWithTheText(t *testing.T) {
	for name, c := range map[string]struct {
		text   string
		node   *yaml.Node
		want   int
		wantOK bool
	}{
		"a value longer than the text": {"abc", &yaml.Node{Value: "abcd"}, 0, false},
		"the whole text":               {"abc", &yaml.Node{Value: "abc"}, 3, true},
		"another value":                {"abc", &yaml.Node{Value: "abd"}, 0, false},
		"a tagged value":               {"\"actual\"\n", &yaml.Node{Style: yaml.TaggedStyle, Value: "actual"}, 0, false},
	} {
		t.Run(name, func(t *testing.T) {
			front := &yamlBlock{text: []byte(c.text)}
			if end, ok := front.findScalarEnd(c.node, 0); end != c.want || ok != c.wantOK {
				t.Errorf("findScalarEnd = (%d, %v), want (%d, %v)", end, ok, c.want, c.wantOK)
			}
		})
	}
}

func TestIsValidScalarSpanRejectsTextThatReadsDifferently(t *testing.T) {
	if isValidScalarSpan([]byte("[unclosed"), 0, 9, "") {
		t.Error("isValidScalarSpan(invalid YAML, empty want) = true")
	}
	if isValidScalarSpan([]byte("actual"), 0, 6, "want") {
		t.Error("isValidScalarSpan(mismatch) = true")
	}
}

func TestCanEscapeBackslashOnlyInDoubleQuotesBeforeACharacter(t *testing.T) {
	for name, c := range map[string]struct {
		front string
		quote byte
		want  bool
	}{
		"single quotes":       {`'\a'`, '\'', false},
		"the end of the text": {`"\`, '"', false},
		"an escaped quote":    {`"\"`, '"', true},
		"a line break":        {"\"\\\n\"", '"', false},
	} {
		t.Run(name, func(t *testing.T) {
			if got := canEscapeBackslash([]byte(c.front), 1, c.quote); got != c.want {
				t.Errorf("canEscapeBackslash(%q) = %v, want %v", c.front, got, c.want)
			}
		})
	}
}

func TestIsEscapedSingleQuoteReadsADoubledQuote(t *testing.T) {
	for name, c := range map[string]struct {
		front  string
		offset int
		quote  byte
		want   bool
	}{
		"double quotes":       {`"''"`, 1, '"', false},
		"the end of the text": {`'a'`, 2, '\'', false},
		"a doubled quote":     {`'''`, 1, '\'', true},
	} {
		t.Run(name, func(t *testing.T) {
			if got := isEscapedSingleQuote([]byte(c.front), c.offset, c.quote); got != c.want {
				t.Errorf("isEscapedSingleQuote(%q, %d) = %v, want %v", c.front, c.offset, got, c.want)
			}
		})
	}
}

func TestFindQuotedEndNeedsBothQuotesOnOneLine(t *testing.T) {
	for name, c := range map[string]struct {
		front  string
		quote  byte
		want   int
		wantOK bool
	}{
		"no quote":             {"abc", '"', 0, false},
		"only a closing quote": {"a'", '\'', 0, false},
		"no closing quote":     {"'unclosed", '\'', 0, false},
		"empty quotes":         {`""`, '"', 2, true},
		"a line break inside":  {"\"a\nb\"", '"', 0, false},
	} {
		t.Run(name, func(t *testing.T) {
			if end, ok := findQuotedEnd([]byte(c.front), 0, c.quote); end != c.want || ok != c.wantOK {
				t.Errorf("findQuotedEnd(%q) = (%d, %v), want (%d, %v)", c.front, end, ok, c.want, c.wantOK)
			}
		})
	}
}

func TestEncodeScalarLikeKeepsTheStyleOnlyWhenTheTextReadsBack(t *testing.T) {
	for name, c := range map[string]struct {
		value string
		style yaml.Style
		want  string
	}{
		"a word YAML reads as a boolean": {"true", 0, `"true"`},
		"a tagged boolean word":          {"true", yaml.TaggedStyle, "true"},
		"a tagged null word":             {"null", yaml.TaggedStyle, `"null"`},
		"CRLF in single quotes":          {"a\r\nb", yaml.SingleQuotedStyle, `"a\r\nb"`},
	} {
		t.Run(name, func(t *testing.T) {
			if got, err := encodeScalarLike(c.value, c.style); err != nil || got != c.want {
				t.Errorf("encodeScalarLike(%q) = (%q, %v), want %q", c.value, got, err, c.want)
			}
		})
	}
}

func TestEncodeScalarLikeWritesAFoldedValueThatReadsBack(t *testing.T) {
	folded, err := encodeScalarLike("a\nb", yaml.FoldedStyle)
	if err != nil {
		t.Fatalf("encodeScalarLike: %v", err)
	}
	var parsed string
	if err := yaml.Unmarshal([]byte(folded), &parsed); err != nil || parsed != "a\nb" {
		t.Errorf("the folded value reads back as %q (%v), want \"a\\nb\"", parsed, err)
	}
}
