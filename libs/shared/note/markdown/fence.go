package markdown

// Fence tracks the position of a scan of the body: inside a fenced code block or
// outside one. It follows the block structure of CommonMark 0.31.2 (appendix "A
// parsing strategy"): a line first continues the open block quotes and list items,
// then opens new ones and at most one leaf block inside the innermost of them, and
// a leaf block that the line does not continue closes together with the containers
// the line left. A paragraph continues lazily on a line that starts no block. Only
// a fenced code block hides its lines; the other leaf blocks are tracked because
// each one decides how the next line is read, so the scan has to see every line.
type Fence struct {
	containers []container
	leaf       leaf
}

type container struct {
	width    int
	isQuote  bool
	hasChild bool
}

type leafKind uint8

const (
	noLeaf leafKind = iota
	paragraphLeaf
	fenceLeaf
	htmlLeaf
	codeLeaf
)

type leaf struct {
	kind     leafKind
	mark     byte
	length   int
	htmlType int
}

type blockStart struct {
	box         container
	leaf        leaf
	isContainer bool
}

// startRules are the restrictions on a block that starts after a paragraph: a
// line after one cannot open indented code or an HTML block of type 7, and a line
// that continues it cannot open an empty list item or one numbered from another
// number than 1.
type startRules struct {
	isAfterParagraph bool
	isInParagraph    bool
}

const (
	minFenceLength = 3
	maxBlockIndent = 3
	codeIndent     = 4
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
func (f *Fence) IsInside() bool { return f.leaf.kind == fenceLeaf }

func updateFence[T string | []byte](f *Fence, line T) bool {
	c := lineCursor[T]{line: line}
	matched := c.matchContainers(f.containers)
	if matched == len(f.containers) {
		if isCrossed, isMatched := matchLeaf(f, &c); isMatched {
			return isCrossed
		}
	}
	return openBlocks(f, &c, matched)
}

func matchLeaf[T string | []byte](f *Fence, c *lineCursor[T]) (isCrossed, isMatched bool) {
	start, column := c.findNonspace()
	text, indent := c.line[start:], column-c.col
	switch f.leaf.kind {
	case fenceLeaf:
		return closeFence(&f.leaf, text, indent), true
	case htmlLeaf:
		return false, matchHTMLLine(&f.leaf, text)
	case codeLeaf:
		return false, indent >= codeIndent || isBlank(text)
	default:
		return false, false
	}
}

func closeFence[T string | []byte](l *leaf, text T, indent int) bool {
	line, ok := readFence(text)
	if !ok || indent > maxBlockIndent || line.mark != l.mark || line.length < l.length || !isBlank(line.info) {
		return false
	}
	*l = leaf{}
	return true
}

func matchHTMLLine[T string | []byte](l *leaf, text T) bool {
	if isBlank(text) && l.htmlType >= blockTagHTML {
		return false
	}
	if isHTMLBlockEnd(text, l.htmlType) {
		*l = leaf{}
	}
	return true
}

func openBlocks[T string | []byte](f *Fence, c *lineCursor[T], matched int) bool {
	isAfterParagraph := f.leaf.kind == paragraphLeaf
	start, ok := readBlockStart(c, startRules{
		isAfterParagraph: isAfterParagraph,
		isInParagraph:    isAfterParagraph && matched == len(f.containers),
	})
	if !ok {
		addLine(f, c, matched)
		return false
	}
	f.closeBlocks(matched)
	for ok && start.isContainer {
		f.openContainer(start.box)
		start, ok = readBlockStart(c, startRules{})
	}
	if !ok {
		addLine(f, c, len(f.containers))
		return false
	}
	f.openLeaf(start.leaf)
	return start.leaf.kind == fenceLeaf
}

func addLine[T string | []byte](f *Fence, c *lineCursor[T], matched int) {
	start, _ := c.findNonspace()
	isBlankLine := isBlank(c.line[start:])
	if f.leaf.kind == paragraphLeaf && !isBlankLine {
		return
	}
	f.closeBlocks(matched)
	if !isBlankLine {
		f.openLeaf(leaf{kind: paragraphLeaf})
	}
}

func readBlockStart[T string | []byte](c *lineCursor[T], rules startRules) (blockStart, bool) {
	start, column := c.findNonspace()
	text := c.line[start:]
	if isBlank(text) {
		return blockStart{}, false
	}
	if column-c.col >= codeIndent {
		return blockStart{leaf: leaf{kind: codeLeaf}}, !rules.isAfterParagraph
	}
	if text[0] == '>' {
		c.skipQuoteMarker(column)
		return blockStart{box: container{isQuote: true}, isContainer: true}, true
	}
	if l, ok := readLeafStart(text, rules); ok {
		return blockStart{leaf: l}, true
	}
	return readItemStart(c, start, column, rules)
}

func readLeafStart[T string | []byte](text T, rules startRules) (leaf, bool) {
	if line, ok := readFence(text); ok {
		return leaf{kind: fenceLeaf, mark: line.mark, length: line.length}, true
	}
	if htmlType := getHTMLBlockType(text); htmlType != 0 && (htmlType != tagHTML || !rules.isAfterParagraph) {
		if isHTMLBlockEnd(text, htmlType) {
			return leaf{}, true
		}
		return leaf{kind: htmlLeaf, htmlType: htmlType}, true
	}
	isHeadingLine := isHeading(text) || isThematicBreak(text) || (rules.isInParagraph && isSetextUnderline(text))
	return leaf{}, isHeadingLine
}

func readItemStart[T string | []byte](c *lineCursor[T], start, column int, rules startRules) (blockStart, bool) {
	text := c.line[start:]
	end, ok := readListMarker(text)
	if !ok || (rules.isInParagraph && !canInterruptParagraph(text, end)) {
		return blockStart{}, false
	}
	content := getContentColumn(c.line, start+end, column+end)
	box := container{width: content - c.col}
	c.advanceTo(content)
	return blockStart{box: box, isContainer: true}, true
}

func (f *Fence) closeBlocks(matched int) {
	f.containers = f.containers[:matched]
	f.leaf = leaf{}
}

func (f *Fence) openContainer(box container) {
	f.markChild()
	f.containers = append(f.containers, box)
}

func (f *Fence) openLeaf(l leaf) {
	f.markChild()
	f.leaf = l
}

func (f *Fence) markChild() {
	if n := len(f.containers); n > 0 {
		f.containers[n-1].hasChild = true
	}
}

// lineCursor is the position in a line up to which the open containers have taken
// it. A tab is taken in columns, so col can stand inside the tab at pos, which
// starts at posCol.
type lineCursor[T string | []byte] struct {
	line   T
	pos    int
	posCol int
	col    int
}

func (c *lineCursor[T]) matchContainers(containers []container) int {
	for i, box := range containers {
		if !c.matchContainer(box) {
			return i
		}
	}
	return len(containers)
}

func (c *lineCursor[T]) matchContainer(box container) bool {
	start, column := c.findNonspace()
	switch {
	case box.isQuote:
		if column-c.col > maxBlockIndent || start == len(c.line) || c.line[start] != '>' {
			return false
		}
		c.skipQuoteMarker(column)
		return true
	case isBlank(c.line[start:]):
		c.advanceTo(column)
		return box.hasChild
	case column-c.col >= box.width:
		c.advanceTo(c.col + box.width)
		return true
	default:
		return false
	}
}

func (c *lineCursor[T]) skipQuoteMarker(column int) {
	c.advanceTo(column + 1)
	if c.pos < len(c.line) && (c.line[c.pos] == ' ' || c.line[c.pos] == '\t') {
		c.advanceTo(c.col + 1)
	}
}

func (c *lineCursor[T]) findNonspace() (int, int) { return readIndent(c.line, c.pos, c.posCol) }

func (c *lineCursor[T]) advanceTo(column int) {
	for c.pos < len(c.line) {
		next := getNextColumn(c.line[c.pos], c.posCol)
		if next > column {
			break
		}
		c.pos, c.posCol = c.pos+1, next
	}
	c.col = column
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

func readIndent[T string | []byte](line T, from, column int) (int, int) {
	for ; from < len(line) && (line[from] == ' ' || line[from] == '\t'); from++ {
		column = getNextColumn(line[from], column)
	}
	return from, column
}

func getNextColumn(b byte, column int) int {
	if b == '\t' {
		return column + tabWidth - column%tabWidth
	}
	return column + 1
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

// fenceLine is the opening or closing line of a fenced block: the character of the fence, its length and the text after it.
type fenceLine[T string | []byte] struct {
	mark   byte
	length int
	info   T
}

func readFence[T string | []byte](text T) (fenceLine[T], bool) {
	var none fenceLine[T]
	if len(text) == 0 || (text[0] != '`' && text[0] != '~') {
		return none, false
	}
	mark := text[0]
	length := 0
	for length < len(text) && text[length] == mark {
		length++
	}
	info := text[length:]
	if length < minFenceLength || (mark == '`' && hasByte(info, '`')) {
		return none, false
	}
	return fenceLine[T]{mark: mark, length: length, info: info}, true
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
