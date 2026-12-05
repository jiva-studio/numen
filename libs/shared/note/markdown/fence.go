package markdown

import "slices"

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
	if f.isParagraph && !isBlockStart(text) {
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
	rest := line[openListItems(f, line, start, indent):]
	f.isParagraph = !isBlank(rest) && !isBlockStart(rest)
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

func openListItems[T string | []byte](f *Fence, line T, start, indent int) int {
	for start < len(line) {
		end, ok := readListMarker(line[start:])
		if !ok {
			return start
		}
		column := getContentColumn(line, start+end, indent+end)
		f.lists = append(f.lists, column)
		start, indent = readIndent(line, start+end, indent+end)
		if indent != column {
			return start
		}
	}
	return start
}

func isBlockStart[T string | []byte](text T) bool {
	if _, _, _, ok := readFence(text); ok {
		return true
	}
	if _, ok := readListMarker(text); ok {
		return true
	}
	return text[0] == '>' || isHeading(text) || isThematicBreak(text)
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

func (f *Fence) isInnermostBlock(indent int) bool {
	column := 0
	if len(f.lists) > 0 {
		column = f.lists[len(f.lists)-1]
	}
	return column <= indent && indent-column <= maxBlockIndent
}
