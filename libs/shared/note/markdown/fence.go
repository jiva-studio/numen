package markdown

import (
	"slices"
	"strings"
)

// Fence tracks the position of a scan of the body: inside a code fence or
// outside one. It follows the CommonMark rules: a fence is a run of at least three
// backticks or tildes indented by at most three columns from the start of its
// block, a backtick fence has no backtick in its info string, and a block closes
// only on a run of its own character at least as long as the opening one with only
// blanks after it. The block of a line inside a list item starts at the content
// column of that item, and a lazy continuation line of a paragraph keeps that item
// open, so the scan has to see every line of the body.
type Fence struct {
	mark        byte
	length      int
	lists       []int
	isParagraph bool
}

const (
	minFenceLength = 3
	maxBlockIndent = 3
	tabWidth       = 4
	maxMarkerSpace = 4
	maxItemNumber  = 9
	maxHeadingMark = 6
	minBreakMarks  = 3
	maxHTMLHead    = 15
)

// IsCrossedBy follows one line, and reports whether that line opens or closes the
// fence.
func (f *Fence) IsCrossedBy(line string) bool { return updateFence(f, line) }

// IsCrossedByBytes follows one line, and reports whether that line opens or closes the
// fence.
func (f *Fence) IsCrossedByBytes(line []byte) bool { return updateFence(f, line) }

// IsInside reports whether the scan is inside a fence.
func (f *Fence) IsInside() bool { return f.mark != 0 }

func updateFence[T string | []byte](f *Fence, line T) bool {
	start, indent := readIndent(line, 0, 0)
	text := line[start:]
	isBlock := indent-f.getBlockColumn(indent) <= maxBlockIndent
	if f.mark != 0 {
		return closeFence(f, text, isBlock)
	}
	if isBlank(text) {
		f.isParagraph = false
		return false
	}
	if f.isParagraph && f.isInnermostBlock(indent) && isSetextUnderline(text) {
		f.isParagraph = false
		return false
	}
	if isParagraphContinuation(f, text, indent, isBlock) {
		return false
	}
	f.closeLists(indent)
	if !isBlock {
		return false
	}
	if mark, length, _, ok := readFence(text); ok {
		f.mark, f.length, f.isParagraph = mark, length, false
		return true
	}
	start, indent = openListItems(f, line, start, indent)
	f.isParagraph = isParagraphStart(line[start:], indent-f.getInnermostColumn())
	return false
}

func closeFence[T string | []byte](f *Fence, text T, isBlock bool) bool {
	mark, length, info, ok := readFence(text)
	if !ok || !isBlock || mark != f.mark || length < f.length || !isBlank(info) {
		return false
	}
	f.mark, f.length = 0, 0
	return true
}

func openListItems[T string | []byte](f *Fence, line T, start, indent int) (int, int) {
	for start < len(line) {
		end, ok := readListMarker(line[start:])
		if !ok {
			return start, indent
		}
		column := getContentColumn(line, start+end, indent+end)
		f.lists = append(f.lists, column)
		start, indent = readIndent(line, start+end, indent+end)
		if indent != column {
			return start, indent
		}
	}
	return start, indent
}

// isParagraphStart reports whether text, indented by indent columns past the start
// of its block, opens a paragraph inside the block quotes and list items it opens
// first: only a paragraph takes a lazy continuation line.
func isParagraphStart[T string | []byte](text T, indent int) bool {
	for {
		if indent > maxBlockIndent || isBlank(text) {
			return false
		}
		if text[0] == '>' {
			start, column := readIndent(text, 1, 1)
			text, indent = text[start:], max(column-2, 0)
			continue
		}
		end, ok := readListMarker(text)
		if !ok {
			return !isBlockStart(text) && (text[0] != '<' || !isHTMLTagLine(string(text)))
		}
		start, column := readIndent(text, end, end)
		text, indent = text[start:], 0
		if column-end > maxMarkerSpace {
			indent = column - end - 1
		}
	}
}

func isParagraphContinuation[T string | []byte](f *Fence, text T, indent int, isBlock bool) bool {
	if !f.isParagraph {
		return false
	}
	if !isBlock {
		return true
	}
	// A line left of the innermost item's content column continues that item's list,
	// not its paragraph, so any list item starts there (cmark 0.31.2 does the same).
	if _, ok := readListMarker(text); ok && f.isLeftOfInnermostItem(indent) {
		return false
	}
	return !isBlockStart(text)
}

func isBlockStart[T string | []byte](text T) bool {
	if _, _, _, ok := readFence(text); ok {
		return true
	}
	if end, ok := readListMarker(text); ok {
		return canInterruptParagraph(text, end)
	}
	return text[0] == '>' || isHeading(text) || isThematicBreak(text) || isHTMLBlockStart(text)
}

func canInterruptParagraph[T string | []byte](text T, markerEnd int) bool {
	if isBlank(text[markerEnd:]) {
		return false
	}
	if text[0] == '-' || text[0] == '+' || text[0] == '*' {
		return true
	}
	number := text[:markerEnd-1]
	for len(number) > 1 && number[0] == '0' {
		number = number[1:]
	}
	return len(number) == 1 && number[0] == '1'
}

func isHTMLBlockStart[T string | []byte](text T) bool {
	if len(text) < 2 || text[0] != '<' {
		return false
	}
	head := string(text[1:min(len(text), maxHTMLHead)])
	if strings.HasPrefix(head, "![CDATA[") || strings.HasPrefix(head, "!--") || head[0] == '?' {
		return true
	}
	head = strings.ToLower(head)
	if head[0] == '!' {
		return len(head) > 1 && head[1] >= 'a' && head[1] <= 'z'
	}
	return isHTMLTagStart(head)
}

func isHTMLTagStart(head string) bool {
	name := strings.TrimPrefix(head, "/")
	end := 0
	for end < len(name) && ((name[end] >= 'a' && name[end] <= 'z') || (name[end] >= '0' && name[end] <= '9')) {
		end++
	}
	tag, after := name[:end], name[end:]
	isTagEnd := after == "" || strings.ContainsAny(after[:1], " \t\r>")
	if len(name) == len(head) && isRawHTMLTag(tag) {
		return isTagEnd
	}
	return isBlockHTMLTag(tag) && (isTagEnd || strings.HasPrefix(after, "/>"))
}

// isHTMLTagLine reports whether text is one complete open or closing tag followed
// only by blanks, which starts an HTML block of CommonMark type 7.
func isHTMLTagLine(text string) bool {
	text = strings.TrimRight(text, " \t\r")
	if len(text) < 3 || text[0] != '<' || text[len(text)-1] != '>' {
		return false
	}
	if text[1] == '/' {
		rest, ok := skipTagName(text[2:])
		return ok && strings.TrimLeft(rest, " \t") == ">"
	}
	rest, ok := skipTagName(text[1:])
	for ok {
		trimmed := strings.TrimLeft(rest, " \t")
		if trimmed == ">" || trimmed == "/>" {
			return true
		}
		if len(trimmed) == len(rest) {
			return false
		}
		rest, ok = skipAttribute(trimmed)
	}
	return false
}

func skipTagName(text string) (string, bool) {
	if !isASCIILetter(text[0]) {
		return text, false
	}
	end := 1
	for end < len(text) && (isASCIILetter(text[end]) || isDigit(text[end]) || text[end] == '-') {
		end++
	}
	return text[end:], true
}

func skipAttribute(text string) (string, bool) {
	if !isASCIILetter(text[0]) && text[0] != '_' && text[0] != ':' {
		return text, false
	}
	end := 1
	for end < len(text) && (isASCIILetter(text[end]) || isDigit(text[end]) || strings.IndexByte("_.:-", text[end]) >= 0) {
		end++
	}
	value := strings.TrimLeft(text[end:], " \t")
	if value == "" || value[0] != '=' {
		return text[end:], true
	}
	return skipAttributeValue(strings.TrimLeft(value[1:], " \t"))
}

func skipAttributeValue(text string) (string, bool) {
	if text == "" {
		return text, false
	}
	if text[0] == '"' || text[0] == '\'' {
		end := strings.IndexByte(text[1:], text[0])
		if end < 0 {
			return text, false
		}
		return text[end+2:], true
	}
	end := 0
	for end < len(text) && strings.IndexByte(" \t\r\"'=<>`", text[end]) < 0 {
		end++
	}
	return text[end:], end > 0
}

func isASCIILetter(b byte) bool { return (b|0x20) >= 'a' && (b|0x20) <= 'z' }

func isDigit(b byte) bool { return b >= '0' && b <= '9' }

func isRawHTMLTag(tag string) bool {
	switch tag {
	case "pre", "script", "style", "textarea":
		return true
	}
	return false
}

func isBlockHTMLTag(tag string) bool {
	switch tag {
	case "address", "article", "aside", "base", "basefont", "blockquote", "body",
		"caption", "center", "col", "colgroup", "dd", "details", "dialog",
		"dir", "div", "dl", "dt", "fieldset", "figcaption", "figure",
		"footer", "form", "frame", "frameset",
		"h1", "h2", "h3", "h4", "h5", "h6", "head", "header", "hr",
		"html", "iframe", "legend", "li", "link", "main", "menu", "menuitem",
		"nav", "noframes", "ol", "optgroup", "option", "p", "param",
		"search", "section", "summary", "table", "tbody", "td",
		"tfoot", "th", "thead", "title", "tr", "track", "ul":
		return true
	}
	return false
}

func isHeading[T string | []byte](text T) bool {
	level := 0
	for level < len(text) && text[level] == '#' {
		level++
	}
	return level > 0 && level <= maxHeadingMark && (level == len(text) || isBlank(text[level:level+1]))
}

func isThematicBreak[T string | []byte](text T) bool {
	mark := text[0]
	if mark != '-' && mark != '*' && mark != '_' {
		return false
	}
	count := 0
	for i := range len(text) {
		switch text[i] {
		case mark:
			count++
		case ' ', '\t', '\r':
		default:
			return false
		}
	}
	return count >= minBreakMarks
}

func (f *Fence) getBlockColumn(indent int) int {
	for _, column := range slices.Backward(f.lists) {
		if column <= indent {
			return column
		}
	}
	return 0
}

func (f *Fence) closeLists(indent int) {
	for len(f.lists) > 0 && f.lists[len(f.lists)-1] > indent {
		f.lists = f.lists[:len(f.lists)-1]
	}
}

func readIndent[T string | []byte](line T, from, column int) (int, int) {
	for ; from < len(line); from++ {
		switch line[from] {
		case ' ':
			column++
		case '\t':
			column += tabWidth - column%tabWidth
		default:
			return from, column
		}
	}
	return from, column
}

func readListMarker[T string | []byte](text T) (int, bool) {
	end := 1
	if text[0] != '-' && text[0] != '+' && text[0] != '*' {
		var ok bool
		if end, ok = readOrderedMarker(text); !ok {
			return 0, false
		}
	}
	if end < len(text) && !isBlank(text[end:end+1]) {
		return 0, false
	}
	return end, true
}

func readOrderedMarker[T string | []byte](text T) (int, bool) {
	end := 0
	for end < len(text) && end < maxItemNumber && text[end] >= '0' && text[end] <= '9' {
		end++
	}
	if end == 0 || end == len(text) || (text[end] != '.' && text[end] != ')') {
		return 0, false
	}
	return end + 1, true
}

func getContentColumn[T string | []byte](line T, markerEnd, markerColumn int) int {
	start, column := readIndent(line, markerEnd, markerColumn)
	if isBlank(line[start:]) || column-markerColumn > maxMarkerSpace {
		return markerColumn + 1
	}
	return column
}

func readFence[T string | []byte](text T) (mark byte, length int, info T, ok bool) {
	if len(text) == 0 || (text[0] != '`' && text[0] != '~') {
		return 0, 0, info, false
	}
	mark = text[0]
	for length < len(text) && text[length] == mark {
		length++
	}
	info = text[length:]
	if length < minFenceLength || (mark == '`' && hasByte(info, '`')) {
		return 0, 0, info, false
	}
	return mark, length, info, true
}

func hasByte[T string | []byte](s T, b byte) bool {
	for i := range len(s) {
		if s[i] == b {
			return true
		}
	}
	return false
}

func isBlank[T string | []byte](s T) bool {
	for i := range len(s) {
		if s[i] != ' ' && s[i] != '\t' && s[i] != '\r' {
			return false
		}
	}
	return true
}

func isSetextUnderline[T string | []byte](text T) bool {
	mark := text[0]
	if mark != '=' && mark != '-' {
		return false
	}
	end := 0
	for end < len(text) && text[end] == mark {
		end++
	}
	return isBlank(text[end:])
}

func (f *Fence) isLeftOfInnermostItem(indent int) bool {
	return len(f.lists) > 0 && indent < f.lists[len(f.lists)-1]
}

func (f *Fence) isInnermostBlock(indent int) bool {
	column := f.getInnermostColumn()
	return column <= indent && indent-column <= maxBlockIndent
}

func (f *Fence) getInnermostColumn() int {
	if len(f.lists) == 0 {
		return 0
	}
	return f.lists[len(f.lists)-1]
}
