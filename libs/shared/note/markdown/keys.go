// The keys the application owns in a note, one at a time: what each holds and
// what it is written as.

package markdown

import (
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Frontmatter is the top-level keys of a note's frontmatter, read and written
// one key at a time. A write replaces the lines of its key and no other.
type Frontmatter struct {
	front *yamlBlock
}

// GetIdentifier returns what the note carries, and whether it carries one.
func (f *Frontmatter) GetIdentifier() (string, bool) {
	node, err := f.front.readMapping()
	if err != nil || node == nil {
		return "", false
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == "id" {
			return strings.TrimSpace(node.Content[i+1].Value), true
		}
	}
	return "", false
}

// SetIdentifier writes the identifier the note is to carry from now on.
func (f *Frontmatter) SetIdentifier(identifier string) error {
	return f.front.put("id", &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: identifier})
}

// GetTitle returns the title declared in the frontmatter and whether it is declared.
// A key with no value is empty, and the note is named by what follows it.
func (f *Frontmatter) GetTitle() (string, bool) {
	node, err := f.front.readMapping()
	if err != nil || node == nil {
		return "", false
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == "title" {
			title := strings.TrimSpace(node.Content[i+1].Value)
			return title, title != ""
		}
	}
	return "", false
}

// SetTitle writes the title the note is shown by from now on.
func (f *Frontmatter) SetTitle(title string) error {
	var node yaml.Node
	// gomutants:disable-next-line BRANCH_IF reason="encoding a Go string into a yaml.Node cannot fail"
	if err := node.Encode(title); err != nil {
		return err
	}
	return f.front.put("title", &node)
}

// List is the names one top-level frontmatter key holds, in the order they
// stand in it. False when the key is not there, and when it holds anything but
// a list. An entry that is not text is not a name and is not among them.
func (f *Frontmatter) List(key string) ([]string, bool) {
	node, err := f.front.readMapping()
	if err != nil || node == nil {
		return nil, false
	}
	items := valueOf(node, key)
	if items == nil || items.Kind != yaml.SequenceNode {
		return nil, false
	}
	out := make([]string, 0, len(items.Content))
	for _, item := range items.Content {
		if item.Kind == yaml.ScalarNode && item.Tag == "!!str" {
			out = append(out, item.Value)
		}
	}
	return out, true
}

// SetList writes the names one top-level frontmatter key holds from now on,
// one to a line. No names removes the key.
//
// A name already in the list is written the way it was written.
func (f *Frontmatter) SetList(key string, names []string) error {
	if len(names) == 0 {
		return f.front.set(key, nil)
	}

	spelled := f.getSpelling(key)
	seq := &yaml.Node{Kind: yaml.SequenceNode}
	for _, name := range names {
		seq.Content = append(seq.Content, &yaml.Node{
			Kind: yaml.ScalarNode, Style: spelled[name], Value: name,
		})
	}
	return f.front.put(key, seq)
}

// Entry is one line of a mapping written under a top-level frontmatter key.
type Entry struct {
	Key        string
	Value      any
	IsVerbatim bool
}

// ListEntryNames returns the keys of the mapping under one top-level frontmatter key, in
// the order it holds them. A key that is not there holds none.
//
// False is a key holding something other than a mapping. Such a value is the
// person's whole, and the entries of a mapping are what this writes.
func (f *Frontmatter) ListEntryNames(key string) ([]string, bool) {
	node, err := f.front.readMapping()
	if err != nil {
		return nil, false
	}
	target := f.findEntries(node, key)
	if target == nil {
		return nil, false
	}
	out := make([]string, 0, len(target.Content)/2)
	for i := 0; i+1 < len(target.Content); i += 2 {
		out = append(out, target.Content[i].Value)
	}
	return out, true
}

func (f *Frontmatter) findEntries(node *yaml.Node, key string) *yaml.Node {
	if node == nil {
		return &yaml.Node{Kind: yaml.MappingNode}
	}
	target := valueOf(node, key)
	switch {
	case target == nil || isNullValue(target):
		return &yaml.Node{Kind: yaml.MappingNode}
	case target.Kind != yaml.MappingNode:
		return nil
	}
	return target
}

// SetMapping writes the entries one top-level frontmatter key holds from now
// on, one to a line and in the order they are given. No entries removes the
// key.
func (f *Frontmatter) SetMapping(key string, entries []Entry) error {
	// gomutants:disable-next-line INTEGER_DECREMENT,BRANCH_IF reason="an empty entries slice produces an empty mapping.Content and executes the same f.front.set(key, nil) below"
	if len(entries) == 0 {
		return f.front.set(key, nil)
	}

	node, err := f.front.readMapping()
	if err != nil {
		return err
	}
	existing := f.findEntries(node, key)
	// gomutants:disable-next-line BRANCH_IF reason="pair returns an empty nodePair when given a nil mapping node"
	if existing == nil {
		existing = &yaml.Node{Kind: yaml.MappingNode}
	}
	mapping := &yaml.Node{Kind: yaml.MappingNode}
	for _, one := range entries {
		was := findPair(existing, one.Key)
		target := was.value
		if !one.IsVerbatim {
			target = &yaml.Node{}
			if err := target.Encode(one.Value); err != nil {
				return err
			}
		}
		if target == nil {
			continue
		}
		name := &yaml.Node{Kind: yaml.ScalarNode, Value: one.Key}
		was.copyLineComment(name, target)
		mapping.Content = append(mapping.Content, name, target)
	}
	if len(mapping.Content) == 0 {
		return f.front.set(key, nil)
	}
	return f.front.put(key, mapping)
}

// SetScalar writes what one top-level frontmatter key holds from now on. An
// empty value removes the key.
func (f *Frontmatter) SetScalar(key, value string) error {
	if value == "" {
		return f.front.set(key, nil)
	}
	return f.SetValue(key, value)
}

// SetValue writes the value of one top-level frontmatter key, in the spelling of its
// own type: a number is written as a number, and true and false as themselves.
func (f *Frontmatter) SetValue(key string, value any) error {
	var node yaml.Node
	if err := node.Encode(value); err != nil {
		return err
	}
	return f.front.put(key, &node)
}

// SetDay writes the day for one top-level frontmatter key, as a date without a time.
func (f *Frontmatter) SetDay(key string, day time.Time) error {
	return f.front.put(key, &yaml.Node{
		Kind: yaml.ScalarNode, Tag: "!!timestamp", Value: day.Format("2006-01-02"),
	})
}

func (f *Frontmatter) getSpelling(key string) map[string]yaml.Style {
	out := map[string]yaml.Style{}
	node, err := f.front.readMapping()
	if err != nil || node == nil {
		return out
	}
	items := valueOf(node, key)
	if items == nil || items.Kind != yaml.SequenceNode {
		return out
	}
	for _, item := range items.Content {
		if item.Kind == yaml.ScalarNode {
			out[item.Value] = item.Style
		}
	}
	return out
}

// Remove deletes one top-level frontmatter key whatever it holds, and does nothing when the key is not there.
func (f *Frontmatter) Remove(key string) error {
	return f.front.set(key, nil)
}
