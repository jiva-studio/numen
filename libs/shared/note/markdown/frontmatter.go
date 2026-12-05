// The frontmatter block, written one key at a time: the lines a key occupies,
// what is put in their place, and the blocks no key of which can be replaced
// alone.

package markdown

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// yamlBlock is the frontmatter as text: the delimiters, the YAML between them,
// and the mapping parsed from it. A write splices the lines of one key into the
// text and parses the result again before it is kept.
type yamlBlock struct {
	open           []byte
	text           []byte
	closeDelimiter []byte
	eol            string
	mapping        *yaml.Node
	isUnterminated bool
}

func render(node *yaml.Node) (string, error) {
	var out bytes.Buffer
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	// gomutants:disable-next-line BRANCH_IF reason="yaml.Encoder writing a valid node to bytes.Buffer cannot fail"
	if err := enc.Encode(node); err != nil {
		return "", err
	}
	// gomutants:disable-next-line BRANCH_IF reason="closing a yaml.Encoder backed by bytes.Buffer cannot fail"
	if err := enc.Close(); err != nil {
		return "", err
	}
	return out.String(), nil
}

func (y *yamlBlock) put(key string, value *yaml.Node) error {
	node, err := y.getWritableNode()
	// gomutants:disable-next-line BRANCH_IF reason="set re-runs getWritableNode and returns the same error before modifying the document"
	if err != nil {
		return err
	}
	name := &yaml.Node{Kind: yaml.ScalarNode, Value: key}
	findPair(node, key).copyLineComment(name, value)
	rendered, err := render(&yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{name, value}})
	// gomutants:disable-next-line BRANCH_IF reason="render on an in-memory key-value MappingNode cannot fail"
	if err != nil {
		return err
	}
	return y.set(key, []byte(strings.ReplaceAll(rendered, "\n", y.eol)))
}

// nodePair holds the key node and the value node of one mapping key, and is
// empty when the mapping has no such key.
type nodePair struct{ name, value *yaml.Node }

func findPair(node *yaml.Node, key string) nodePair {
	if node == nil || node.Kind != yaml.MappingNode {
		return nodePair{}
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return nodePair{name: node.Content[i], value: node.Content[i+1]}
		}
	}
	return nodePair{}
}

func valueOf(item *yaml.Node, key string) *yaml.Node {
	if item.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(item.Content); i += 2 {
		if item.Content[i].Value == key {
			return item.Content[i+1]
		}
	}
	return nil
}

func (p nodePair) copyLineComment(name, value *yaml.Node) {
	if p.name == nil {
		return
	}
	name.LineComment = p.name.LineComment
	if value != p.value {
		value.LineComment = p.value.LineComment
	}
}

func (y *yamlBlock) set(key string, rendered []byte) error {
	node, err := y.getWritableNode()
	if err != nil {
		return err
	}
	rendered = addIndentToLines(rendered, y.getNodeIndent(node))

	start, end, found := y.findSpan(node, key)
	if !found {
		return y.appendKey(node, rendered)
	}

	// gomutants:disable-next-line ARITHMETIC_BASE,INVERT_NEGATIVES reason="slice capacity hint does not alter the appended frontmatter bytes"
	front := make([]byte, 0, len(y.text)-(end-start)+len(rendered))
	front = append(front, y.text[:start]...)
	front = append(front, rendered...)
	return y.commit(append(front, y.text[end:]...))
}

func (y *yamlBlock) appendKey(node *yaml.Node, rendered []byte) error {
	if len(rendered) == 0 {
		return nil
	}
	front := append([]byte(nil), y.text...)
	if len(front) > 0 && !hasTrailingBreak(front) {
		front = append(front, y.eol...)
	}
	if err := y.commit(append(front, rendered...)); err != nil {
		return err
	}
	if node == nil && len(y.open) == 0 {
		// A note with no frontmatter grows one.
		y.open = []byte("---" + y.eol)
		y.closeDelimiter = []byte("---" + y.eol)
	}
	return nil
}

func (y *yamlBlock) commit(front []byte) error {
	was, wasMapping := y.text, y.mapping
	y.text, y.mapping = front, nil
	if _, err := y.readMapping(); err != nil {
		y.text, y.mapping = was, wasMapping
		return err
	}
	return nil
}

func (y *yamlBlock) replaceRange(start, end int, rendered []byte) {
	// gomutants:disable-next-line ARITHMETIC_BASE,INVERT_NEGATIVES reason="slice capacity hint does not alter the appended frontmatter bytes"
	front := make([]byte, 0, len(y.text)-(end-start)+len(rendered))
	front = append(front, y.text[:start]...)
	front = append(front, rendered...)
	y.text, y.mapping = append(front, y.text[end:]...), nil
}

func (y *yamlBlock) getNodeIndent(node *yaml.Node) string {
	if node == nil || len(node.Content) == 0 {
		return ""
	}
	lines := getLineOffsets(y.text)
	targetLine := node.Content[0].Line
	if targetLine < 1 || targetLine >= len(lines) {
		return ""
	}
	return getIndent(string(y.text[lines[targetLine-1]:lines[targetLine]]))
}

func addIndentToLines(rendered []byte, indent string) []byte {
	// gomutants:disable-next-line EXPRESSION_REMOVE,INVERT_LOGICAL,INTEGER_DECREMENT,BRANCH_IF reason="empty indent or empty input produces the same byte sequence through the loop"
	if indent == "" || len(rendered) == 0 {
		return rendered
	}
	// gomutants:disable-next-line ARITHMETIC_BASE,INTEGER_DECREMENT,INTEGER_INCREMENT reason="slice capacity hint does not alter the indented output bytes"
	out := make([]byte, 0, len(rendered)+4*len(indent))
	for pos := 0; pos < len(rendered); {
		end := len(rendered)
		if next := bytes.IndexByte(rendered[pos:], '\n'); next >= 0 {
			end = pos + next + 1
		}
		if len(bytes.TrimSpace(rendered[pos:end])) > 0 {
			out = append(out, indent...)
		}
		out = append(out, rendered[pos:end]...)
		pos = end
	}
	return out
}

func (y *yamlBlock) findSpan(node *yaml.Node, key string) (start, end int, found bool) {
	if node == nil {
		return 0, 0, false
	}
	// gomutants:disable-next-line INTEGER_INCREMENT reason="any negative sentinel triggers the keyIdx < 0 check when the key is absent"
	keyIdx := -1
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			keyIdx = i
			break
		}
	}
	if keyIdx < 0 {
		return 0, 0, false
	}

	lines := getLineOffsets(y.text)
	keyLine := node.Content[keyIdx].Line
	if keyLine < 1 || keyLine >= len(lines) {
		return 0, 0, false
	}

	last := max(
		// gomutants:disable-next-line CONDITIONALS_BOUNDARY reason="assigning keyLine when last equals keyLine leaves last unchanged"
		y.endLine(lines, node.Content[keyIdx+1], node.Content[keyIdx].Column), keyLine)
	// gomutants:disable-next-line CONDITIONALS_BOUNDARY reason="clamping last when equal to the bound leaves last unchanged"
	if keyIdx+2 < len(node.Content) && last > node.Content[keyIdx+2].Line-1 {
		last = node.Content[keyIdx+2].Line - 1
	}
	// gomutants:disable-next-line CONDITIONALS_BOUNDARY reason="clamping last when equal to len(lines)-1 leaves last unchanged"
	if last > len(lines)-1 {
		last = len(lines) - 1
	}
	return lines[keyLine-1], lines[last], true
}

func (y *yamlBlock) endLine(lines []int, node *yaml.Node, column int) int {
	if node == nil || node.Line < 1 {
		return 0
	}
	if node.Style&yaml.FlowStyle != 0 && (node.Kind == yaml.MappingNode || node.Kind == yaml.SequenceNode) {
		if last, found := y.endLineOfFlow(lines, node); found {
			return last
		}
	}
	switch node.Kind {
	case yaml.MappingNode:
		return y.endLineOfMapping(lines, node)
	case yaml.SequenceNode:
		return y.endLineOfSequence(lines, node)
	default:
		return y.endLineOfScalar(lines, node, column)
	}
}

func (y *yamlBlock) endLineOfMapping(lines []int, node *yaml.Node) int {
	last := node.Line
	for i := 0; i+1 < len(node.Content); i += 2 {
		// gomutants:disable-next-line CONDITIONALS_BOUNDARY reason="updating last when end equals last leaves last unchanged"
		if end := y.endLine(lines, node.Content[i+1], node.Content[i].Column); end > last {
			last = end
		}
	}
	return last
}

func (y *yamlBlock) endLineOfSequence(lines []int, node *yaml.Node) int {
	last := node.Line
	for _, item := range node.Content {
		// gomutants:disable-next-line CONDITIONALS_BOUNDARY reason="updating last when end equals last leaves last unchanged"
		if end := y.endLine(lines, item, node.Column); end > last {
			last = end
		}
	}
	return last
}

func (y *yamlBlock) endLineOfScalar(lines []int, node *yaml.Node, column int) int {
	last := node.Line
	for lineIdx := node.Line + 1; lineIdx < len(lines); lineIdx++ {
		text := y.text[lines[lineIdx-1]:lines[lineIdx]]
		if len(bytes.TrimSpace(text)) == 0 {
			continue
		}
		if len(text)-len(bytes.TrimLeft(text, " \t")) < column {
			break
		}
		last = lineIdx
	}
	return last
}

func (y *yamlBlock) readMapping() (*yaml.Node, error) {
	if y.mapping != nil {
		return y.mapping, nil
	}
	// gomutants:disable-next-line INTEGER_DECREMENT,BRANCH_IF reason="yaml.Unmarshal on whitespace-only bytes produces an empty document handled identically below"
	if len(bytes.TrimSpace(y.text)) == 0 {
		return nil, nil
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(y.text, &doc); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnreadable, err)
	}
	if len(doc.Content) == 0 {
		return nil, nil
	}
	node := doc.Content[0]
	if node.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("%w: it is not a mapping", ErrUnreadable)
	}
	// A key written twice names two values, and which of them the note holds is
	// not a question the block answers.
	// gomutants:disable-next-line ARITHMETIC_BASE,INTEGER_DECREMENT,INTEGER_INCREMENT reason="map capacity hint does not change duplicate key detection"
	content := make(map[string]bool, len(node.Content)/2)
	// gomutants:disable-next-line INTEGER_DECREMENT,CONDITIONALS_BOUNDARY reason="yaml.Unmarshal produces an even number of Content nodes for MappingNode"
	for i := 0; i+1 < len(node.Content); i += 2 {
		key := node.Content[i].Value
		if content[key] {
			return nil, fmt.Errorf("%w: %s is written twice", ErrUnreadable, key)
		}
		content[key] = true
	}
	y.mapping = node
	return node, nil
}

func (y *yamlBlock) getWritableNode() (*yaml.Node, error) {
	if y.isUnterminated {
		return nil, ErrUnterminated
	}
	node, err := y.readMapping()
	// gomutants:disable-next-line EXPRESSION_REMOVE reason="hasAnchor and isFlowCollection both return false for a nil node"
	if err != nil || node == nil {
		// gomutants:disable-next-line RETURN_ZERO reason="readMapping always returns a nil node whenever err is non-nil"
		return node, err
	}
	if hasAnchor(node) {
		return nil, ErrAnchored
	}
	if isFlowCollection(node) {
		return nil, ErrInline
	}
	return node, nil
}

// ErrInline is returned for a block whose keys share lines. The block is left unchanged.
// Writes replace the lines a key occupies, which is the key's own span only while
// one line holds one key, as `{title: T, id: b}` does not.
// A value on one line, such as `load: {cpu: 50}`, is replaced as usual.
var ErrInline = errors.New("this frontmatter is written on one line, and cannot be changed a key at a time")

// ErrAnchored is a frontmatter carrying a YAML anchor. Nothing is changed in it.
//
// An anchor is read by an alias somewhere else in the block, and a splice puts
// down a value carrying no anchor. The alias then points at nothing, and the
// note stops opening at all.
var ErrAnchored = errors.New("this frontmatter has a YAML anchor, and cannot be changed a key at a time")

func hasAnchor(node *yaml.Node) bool {
	if node == nil {
		return false
	}
	if node.Anchor != "" || node.Kind == yaml.AliasNode {
		return true
	}
	return slices.ContainsFunc(node.Content, hasAnchor)
}

// ErrUnterminated is a note that opens a frontmatter block and never closes it.
// Nothing is changed in it.
var ErrUnterminated = errors.New("this note opens a frontmatter block that is never closed")

func isFlowCollection(node *yaml.Node) bool {
	if node == nil {
		return false
	}
	return node.Style&yaml.FlowStyle != 0 &&
		(node.Kind == yaml.MappingNode || node.Kind == yaml.SequenceNode)
}

func isNullValue(node *yaml.Node) bool {
	return node.Kind == yaml.ScalarNode && node.Tag == "!!null" && node.Value == ""
}

func hasFlowStyle(node *yaml.Node) bool {
	if isFlowCollection(node) {
		return true
	}
	return slices.ContainsFunc(node.Content, hasFlowStyle)
}

func (y *yamlBlock) endLineOfFlow(lines []int, node *yaml.Node) (int, bool) {
	if node.Line >= len(lines) {
		return 0, false
	}
	// yaml.Node counts columns in characters, not bytes.
	pos := lines[node.Line-1]
	for range node.Column - 1 {
		_, size := utf8.DecodeRune(y.text[pos:])
		pos += size
	}
	end, found := findFlowEnd(y.text, pos)
	if !found {
		return 0, false
	}
	line, _ := slices.BinarySearch(lines, end+1)
	return line, true
}

func findFlowEnd(text []byte, start int) (int, bool) {
	if start >= len(text) || (text[start] != '[' && text[start] != '{') {
		return 0, false
	}
	depth := 0
	for i := start; i < len(text); i++ {
		switch text[i] {
		case '[', '{':
			depth++
		case ']', '}':
			depth--
			if depth == 0 {
				return i, true
			}
		case '"', '\'':
			if isTokenStart(text, i) {
				i = skipQuoted(text, i)
			}
		case '#':
			if isTokenStart(text, i) {
				i = skipLine(text, i)
			}
		}
	}
	return 0, false
}

func isTokenStart(text []byte, i int) bool {
	return i == 0 || bytes.IndexByte([]byte("[{,: \t\r\n"), text[i-1]) >= 0
}

func skipQuoted(text []byte, open int) int {
	quote := text[open]
	for i := open + 1; i < len(text); i++ {
		switch {
		case quote == '"' && text[i] == '\\':
			i++
		case quote == '\'' && text[i] == '\'' && i+1 < len(text) && text[i+1] == '\'':
			i++
		case text[i] == quote:
			return i
		}
	}
	return len(text)
}

func skipLine(text []byte, from int) int {
	if next := bytes.IndexByte(text[from:], '\n'); next >= 0 {
		return from + next
	}
	return len(text)
}
