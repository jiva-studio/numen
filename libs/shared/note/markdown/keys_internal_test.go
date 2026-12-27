package markdown

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

type failingYAMLMarshaler struct{}

func (failingYAMLMarshaler) MarshalYAML() (any, error) {
	return nil, errors.New("marshal failed")
}

func TestReadingAKeyOfEmptyOrUnreadableFrontmatterFindsNothing(t *testing.T) {
	for name, text := range map[string]string{
		"empty":      "",
		"unreadable": ": bad",
	} {
		t.Run(name, func(t *testing.T) {
			keys := (&Document{front: &yamlBlock{text: []byte(text)}}).Frontmatter()
			if id, ok := keys.GetIdentifier(); id != "" || ok {
				t.Errorf("GetIdentifier = (%q, %v)", id, ok)
			}
			if title, ok := keys.GetTitle(); title != "" || ok {
				t.Errorf("GetTitle = (%q, %v)", title, ok)
			}
			if list, ok := keys.List("tags"); list != nil || ok {
				t.Errorf("List = (%v, %v)", list, ok)
			}
			if spelled := keys.getSpelling("tags"); spelled == nil || len(spelled) != 0 {
				t.Errorf("getSpelling = %v, want a non-nil empty map", spelled)
			}
		})
	}
}

func TestListEntryNamesRejectsUnreadableFrontmatter(t *testing.T) {
	d := &Document{front: &yamlBlock{text: []byte(": bad")}}
	if names, ok := d.Frontmatter().ListEntryNames("load"); names != nil || ok {
		t.Errorf("ListEntryNames = (%v, %v), want (nil, false)", names, ok)
	}
}

func TestReadingAKeyWithoutAValueFindsNothing(t *testing.T) {
	for _, key := range []string{"id", "title"} {
		t.Run(key, func(t *testing.T) {
			d := &Document{front: &yamlBlock{
				mapping: &yaml.Node{
					Kind:    yaml.MappingNode,
					Content: []*yaml.Node{{Kind: yaml.ScalarNode, Value: key}},
				},
			}}
			if id, ok := d.Frontmatter().GetIdentifier(); id != "" || ok {
				t.Errorf("GetIdentifier = (%q, %v)", id, ok)
			}
			if title, ok := d.Frontmatter().GetTitle(); title != "" || ok {
				t.Errorf("GetTitle = (%q, %v)", title, ok)
			}
		})
	}
}

func TestIdentifierAndTitleSkipAValueEqualToTheKey(t *testing.T) {
	d := reopen(t, "---\nother: id\nid: real-id\nother2: title\ntitle: real-title\n---\n")
	if id, ok := d.Frontmatter().GetIdentifier(); !ok || id != "real-id" {
		t.Errorf("GetIdentifier = (%q, %v), want real-id", id, ok)
	}
	if title, ok := d.Frontmatter().GetTitle(); !ok || title != "real-title" {
		t.Errorf("GetTitle = (%q, %v), want real-title", title, ok)
	}
}

func TestATitleOfSpacesIsNoTitle(t *testing.T) {
	d := reopen(t, "---\ntitle: \"   \"\n---\n")
	if title, ok := d.Frontmatter().GetTitle(); title != "" || ok {
		t.Errorf("GetTitle = (%q, %v), want empty and false", title, ok)
	}
}

func TestListSkipsAnItemThatIsNotAScalar(t *testing.T) {
	d := &Document{front: &yamlBlock{
		mapping: &yaml.Node{
			Kind: yaml.MappingNode,
			Content: []*yaml.Node{
				{Kind: yaml.ScalarNode, Value: "tags"},
				{
					Kind: yaml.SequenceNode,
					Content: []*yaml.Node{
						{Kind: yaml.MappingNode, Tag: "!!str", Value: "skip"},
						{Kind: yaml.ScalarNode, Tag: "!!str", Value: "keep"},
					},
				},
			},
		},
	}}
	if list, ok := d.Frontmatter().List("tags"); !ok || !reflect.DeepEqual(list, []string{"keep"}) {
		t.Errorf("List = (%v, %v), want [keep]", list, ok)
	}
}

func TestListEntryNamesReadsOnlyAMapping(t *testing.T) {
	d := reopen(t, "---\nload:\nscalar: 1\nmeta:\n  a: 1\n  b: 2\n  c: 3\n---\n")
	for name, c := range map[string]struct {
		key    string
		want   []string
		wantOK bool
	}{
		"a null value":  {"load", []string{}, true},
		"a missing key": {"missing", []string{}, true},
		"a scalar":      {"scalar", nil, false},
		"a mapping":     {"meta", []string{"a", "b", "c"}, true},
	} {
		t.Run(name, func(t *testing.T) {
			if names, ok := d.Frontmatter().ListEntryNames(c.key); ok != c.wantOK || !reflect.DeepEqual(names, c.want) {
				t.Errorf("ListEntryNames(%s) = (%v, %v), want (%v, %v)", c.key, names, ok, c.want, c.wantOK)
			}
		})
	}
}

func TestListEntryNamesSkipsAnEntryWithoutAValue(t *testing.T) {
	d := &Document{front: &yamlBlock{
		mapping: &yaml.Node{
			Kind: yaml.MappingNode,
			Content: []*yaml.Node{
				{Value: "meta"},
				{Kind: yaml.MappingNode, Content: []*yaml.Node{{Value: "orphan"}}},
			},
		},
	}}
	if names, ok := d.Frontmatter().ListEntryNames("meta"); !ok || len(names) != 0 {
		t.Errorf("ListEntryNames = %v, %v, want empty and true", names, ok)
	}
}

func TestFindEntriesReturnsAnEmptyMappingWithoutFrontmatter(t *testing.T) {
	d := &Document{front: &yamlBlock{}}
	if got := d.Frontmatter().findEntries(nil, "load"); got == nil || got.Kind != yaml.MappingNode {
		t.Errorf("findEntries(nil) = %+v, want a mapping", got)
	}
}

func TestGetSpellingOfAScalarIsEmpty(t *testing.T) {
	d := reopen(t, "---\nscalar: 1\n---\n")
	if got := d.Frontmatter().getSpelling("scalar"); got == nil || len(got) != 0 {
		t.Errorf("getSpelling(scalar) = %v, want a non-nil empty map", got)
	}
}

func TestSetMappingRejectsUnreadableFrontmatter(t *testing.T) {
	d := &Document{front: &yamlBlock{isUnterminated: true, text: []byte(": bad")}}
	if err := d.Frontmatter().SetMapping("load", []Entry{{Key: "a", Value: 1}}); !errors.Is(err, ErrUnreadable) {
		t.Errorf("SetMapping = %v, want ErrUnreadable", err)
	}
}

func TestAValueThatCannotBeEncodedIsAnError(t *testing.T) {
	d := reopen(t, "---\nload:\n---\n")
	if err := d.Frontmatter().SetMapping("load", []Entry{{Key: "a", Value: failingYAMLMarshaler{}}}); err == nil {
		t.Error("SetMapping of a value that cannot be encoded succeeded")
	}
	if err := d.Frontmatter().SetValue("load", failingYAMLMarshaler{}); err == nil {
		t.Error("SetValue of a value that cannot be encoded succeeded")
	}
}

func TestSetMappingSkipsAVerbatimEntryTheNoteDoesNotHave(t *testing.T) {
	d := reopen(t, "---\nid: 01J8\nload:\n  sat: 50\n---\n")
	if err := d.Frontmatter().SetMapping("load", []Entry{{Key: "missing", IsVerbatim: true}, {Key: "sat", IsVerbatim: true}}); err != nil {
		t.Fatalf("SetMapping with one missing entry: %v", err)
	}
	if names, ok := d.Frontmatter().ListEntryNames("load"); !ok || !reflect.DeepEqual(names, []string{"sat"}) {
		t.Errorf("ListEntryNames = (%v, %v), want [sat]", names, ok)
	}

	if err := d.Frontmatter().SetMapping("load", []Entry{{Key: "missing", IsVerbatim: true}}); err != nil {
		t.Fatalf("SetMapping with only a missing entry: %v", err)
	}
	if strings.Contains(string(d.Bytes()), "load:") {
		t.Errorf("a mapping with no entries kept its key:\n%s", d.Bytes())
	}
}

func TestSetMappingWritesTheFirstKeyOfAnEmptyBlock(t *testing.T) {
	d := reopen(t, "---\n---\n")
	if err := d.Frontmatter().SetMapping("meta", []Entry{{Key: "author", Value: "Ada"}}); err != nil {
		t.Fatalf("SetMapping: %v", err)
	}
	if got, want := string(d.Bytes()), "---\nmeta:\n  author: Ada\n---\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestSetListReplacesAMapping(t *testing.T) {
	d := reopen(t, "---\ntags:\n  \"a\": 1\n---\n")
	if err := d.Frontmatter().SetList("tags", []string{"a"}); err != nil {
		t.Fatalf("SetList: %v", err)
	}
	if got, want := string(d.Bytes()), "---\ntags:\n  - a\n---\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestSetListReplacesAMultiLineFlowSequence(t *testing.T) {
	d, err := Open([]byte("---\ntags: [port,\n  sea\n  ]\ntitle: T\n---\nbody\n"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}

	if err := d.Frontmatter().SetList("tags", []string{"wharf"}); err != nil {
		t.Fatalf("SetList: %v: the span of tags ends before the closing bracket", err)
	}

	got := Parse(domain.FileStat{Path: "a.md"}, d.Bytes())
	if got.FrontmatterErr != "" {
		t.Fatalf("the note stopped being readable: %s\n%s", got.FrontmatterErr, d.Bytes())
	}
	if !reflect.DeepEqual(got.Frontmatter["tags"], []any{"wharf"}) || got.Frontmatter["title"] != "T" {
		t.Errorf("frontmatter = %v, want tags [wharf] and title T\n%s", got.Frontmatter, d.Bytes())
	}
}

func TestRemovingAScalarFromANoteWithoutFrontmatterChangesNothing(t *testing.T) {
	d := reopen(t, "# Body\n")
	if err := d.Frontmatter().SetScalar("missing", ""); err != nil {
		t.Fatalf("SetScalar: %v", err)
	}
	if got := string(d.Bytes()); got != "# Body\n" {
		t.Errorf("the note became %q", got)
	}
}
