// Package diff builds a unified diff of two texts and counts its changed lines.
package diff

import (
	"fmt"
	"strings"
)

type editKind int

const (
	opEqual editKind = iota
	opInsert
	opDelete
)

type editItem struct {
	kind editKind
	text string
}

type diffHunk struct {
	origStart int
	origLen   int
	propStart int
	propLen   int
	lines     []string
}

// CreateUnified creates a unified diff between original and proposed content.
func CreateUnified(filePath, original, proposed string) (string, int, int) {
	// gomutants:disable-next-line BRANCH_IF reason="Identical inputs also produce zero hunks and return the same empty diff result."
	if original == proposed {
		return "", 0, 0
	}

	origLines := splitLines(original)
	propLines := splitLines(proposed)

	script := computeEditScript(origLines, propLines)
	additions, deletions := countScriptChanges(script)
	hunks := buildHunks(script, 3)
	if len(hunks) == 0 {
		return "", 0, 0
	}

	var builder strings.Builder
	fmt.Fprintf(&builder, "--- a/%s\n", filePath)
	fmt.Fprintf(&builder, "+++ b/%s\n", filePath)

	for _, hunk := range hunks {
		fmt.Fprintf(&builder, "@@ -%d,%d +%d,%d @@\n", hunk.origStart, hunk.origLen, hunk.propStart, hunk.propLen)
		for _, line := range hunk.lines {
			builder.WriteString(line)
			builder.WriteString("\n")
		}
	}

	return builder.String(), additions, deletions
}

// CountChanges counts additions and deletions in unified diff text.
func CountChanges(diffText string) (int, int) {
	var additions, deletions int
	lines := strings.SplitSeq(diffText, "\n")
	for line := range lines {
		if strings.HasPrefix(line, "+++") || strings.HasPrefix(line, "---") {
			continue
		}
		if strings.HasPrefix(line, "+") {
			additions++
		} else if strings.HasPrefix(line, "-") {
			deletions++
		}
	}
	return additions, deletions
}

func countScriptChanges(script []editItem) (int, int) {
	var additions, deletions int
	for _, item := range script {
		switch item.kind {
		case opInsert:
			additions++
		case opDelete:
			deletions++
		case opEqual:
		}
	}
	return additions, deletions
}

func splitLines(content string) []string {
	if content == "" {
		return nil
	}
	normalized := strings.ReplaceAll(content, "\r\n", "\n")
	normalized = strings.TrimSuffix(normalized, "\n")
	return strings.Split(normalized, "\n")
}

func computeEditScript(orig, prop []string) []editItem {
	builder := &editScriptBuilder{script: nil}
	builder.addDiff(orig, prop)
	return groupDeletesFirst(builder.script)
}

type editScriptBuilder struct {
	script []editItem
}

func (b *editScriptBuilder) addDiff(orig, prop []string) {
	prefix := countCommonPrefix(orig, prop)
	b.addLines(opEqual, orig[:prefix])
	orig, prop = orig[prefix:], prop[prefix:]

	suffix := countCommonSuffix(orig, prop)
	tail := orig[len(orig)-suffix:]
	orig, prop = orig[:len(orig)-suffix], prop[:len(prop)-suffix]

	b.addMiddle(orig, prop)
	b.addLines(opEqual, tail)
}

func (b *editScriptBuilder) addMiddle(orig, prop []string) {
	x, y, found := findMiddleSnake(orig, prop)
	if !found {
		b.addLines(opDelete, orig)
		b.addLines(opInsert, prop)
		return
	}
	b.addDiff(orig[:x], prop[:y])
	b.addDiff(orig[x:], prop[y:])
}

func (b *editScriptBuilder) addLines(kind editKind, lines []string) {
	for _, line := range lines {
		b.script = append(b.script, editItem{kind: kind, text: line})
	}
}

func countCommonPrefix(orig, prop []string) int {
	limit := min(len(orig), len(prop))
	count := 0
	for count < limit && orig[count] == prop[count] {
		count++
	}
	return count
}

func countCommonSuffix(orig, prop []string) int {
	limit := min(len(orig), len(prop))
	count := 0
	for count < limit && orig[len(orig)-1-count] == prop[len(prop)-1-count] {
		count++
	}
	return count
}

// snakeSearch runs Myers' forward and reverse searches at once and keeps one
// furthest-reaching row per direction, so a search over n and m lines takes
// O(n+m) memory instead of the O(n·m) of an LCS table.
type snakeSearch struct {
	orig      []string
	prop      []string
	delta     int
	offset    int
	isOdd     bool
	forward   []int
	reverse   []int
	fwdStart  int
	fwdEnd    int
	backStart int
	backEnd   int
}

func findMiddleSnake(orig, prop []string) (int, int, bool) {
	if len(orig) == 0 || len(prop) == 0 {
		return 0, 0, false
	}
	search := newSnakeSearch(orig, prop)
	for d := range search.offset {
		if x, y, found := search.stepForward(d); found {
			return x, y, true
		}
		if x, y, found := search.stepReverse(d); found {
			return x, y, true
		}
	}
	return 0, 0, false
}

func newSnakeSearch(orig, prop []string) *snakeSearch {
	maxD := (len(orig) + len(prop) + 1) / 2
	forward := make([]int, 2*maxD+2)
	reverse := make([]int, 2*maxD+2)
	for i := range forward {
		forward[i] = -1
		reverse[i] = -1
	}
	forward[maxD+1] = 0
	reverse[maxD+1] = 0
	delta := len(orig) - len(prop)
	return &snakeSearch{
		orig:      orig,
		prop:      prop,
		delta:     delta,
		offset:    maxD,
		isOdd:     delta%2 != 0,
		forward:   forward,
		reverse:   reverse,
		fwdStart:  0,
		fwdEnd:    0,
		backStart: 0,
		backEnd:   0,
	}
}

func (s *snakeSearch) stepForward(d int) (int, int, bool) {
	for k := -d + s.fwdStart; k <= d-s.fwdEnd; k += 2 {
		x := findDiagonalStart(s.forward, s.offset+k, k, d)
		y := x - k
		for x < len(s.orig) && y < len(s.prop) && s.orig[x] == s.prop[y] {
			x++
			y++
		}
		s.forward[s.offset+k] = x
		switch {
		case x > len(s.orig):
			s.fwdEnd += 2
		case y > len(s.prop):
			s.fwdStart += 2
		case s.isOdd && s.hasReverseOverlap(k, x):
			return x, y, true
		}
	}
	return 0, 0, false
}

func (s *snakeSearch) stepReverse(d int) (int, int, bool) {
	n, m := len(s.orig), len(s.prop)
	for k := -d + s.backStart; k <= d-s.backEnd; k += 2 {
		x := findDiagonalStart(s.reverse, s.offset+k, k, d)
		y := x - k
		for x < n && y < m && s.orig[n-x-1] == s.prop[m-y-1] {
			x++
			y++
		}
		s.reverse[s.offset+k] = x
		switch {
		case x > n:
			s.backEnd += 2
		case y > m:
			s.backStart += 2
		case !s.isOdd:
			if fx, fy, found := s.findForwardOverlap(k, x); found {
				return fx, fy, true
			}
		}
	}
	return 0, 0, false
}

func (s *snakeSearch) hasReverseOverlap(k, x int) bool {
	index := s.offset + s.delta - k
	if index < 0 || index >= len(s.reverse) || s.reverse[index] == -1 {
		return false
	}
	return x >= len(s.orig)-s.reverse[index]
}

func (s *snakeSearch) findForwardOverlap(k, x int) (int, int, bool) {
	index := s.offset + s.delta - k
	if index < 0 || index >= len(s.forward) || s.forward[index] == -1 {
		return 0, 0, false
	}
	fx := s.forward[index]
	if fx < len(s.orig)-x {
		return 0, 0, false
	}
	return fx, fx - (index - s.offset), true
}

func findDiagonalStart(row []int, index, k, d int) int {
	if k == -d || (k != d && row[index-1] < row[index+1]) {
		return row[index+1]
	}
	return row[index-1] + 1
}

func groupDeletesFirst(script []editItem) []editItem {
	grouped := make([]editItem, 0, len(script))
	var inserts []editItem
	for _, item := range script {
		switch item.kind {
		case opDelete:
			grouped = append(grouped, item)
		case opInsert:
			inserts = append(inserts, item)
		case opEqual:
			grouped = append(grouped, inserts...)
			inserts = inserts[:0]
			grouped = append(grouped, item)
		}
	}
	return append(grouped, inserts...)
}

type hunkCollector struct {
	contextLines    int
	hunks           []diffHunk
	currentLines    []string
	origStart       int
	origLen         int
	propStart       int
	propLen         int
	inHunk          bool
	trailingContext int
	origLine        int
	propLine        int
}

func newHunkCollector(contextLines int) *hunkCollector {
	return &hunkCollector{
		contextLines:    contextLines,
		hunks:           nil,
		currentLines:    nil,
		origStart:       0,
		origLen:         0,
		propStart:       0,
		propLen:         0,
		inHunk:          false,
		trailingContext: 0,
		origLine:        1,
		propLine:        1,
	}
}

func (c *hunkCollector) handleEqual(script []editItem, idx int) {
	item := script[idx]
	if !c.inHunk {
		c.origLine++
		c.propLine++
		return
	}

	c.currentLines = append(c.currentLines, " "+item.text)
	c.origLen++
	c.propLen++
	c.trailingContext++

	if c.trailingContext > c.contextLines && !hasUpcomingChanges(script, idx+1, c.contextLines) {
		c.flushHunk()
	}

	c.origLine++
	c.propLine++
}

func (c *hunkCollector) handleDifference(script []editItem, idx int) {
	item := script[idx]
	if !c.inHunk {
		c.openHunk(script, idx)
	}

	c.trailingContext = 0
	switch item.kind {
	case opDelete:
		c.currentLines = append(c.currentLines, "-"+item.text)
		c.origLen++
		c.origLine++
	case opInsert:
		c.currentLines = append(c.currentLines, "+"+item.text)
		c.propLen++
		c.propLine++
	case opEqual:
	}
}

func (c *hunkCollector) openHunk(script []editItem, idx int) {
	c.inHunk = true
	leadingStart := max(0, idx-c.contextLines)
	c.origStart = c.origLine - (idx - leadingStart)
	c.propStart = c.propLine - (idx - leadingStart)

	for k := leadingStart; k < idx; k++ {
		c.currentLines = append(c.currentLines, " "+script[k].text)
		c.origLen++
		c.propLen++
	}
}

func (c *hunkCollector) flushHunk() {
	if !c.inHunk || len(c.currentLines) == 0 {
		return
	}
	// gomutants:disable-next-line CONDITIONALS_BOUNDARY reason="Zero excess when trailingContext equals contextLines is a no-op slice and subtraction."
	if c.trailingContext > c.contextLines {
		excess := c.trailingContext - c.contextLines
		c.currentLines = c.currentLines[:len(c.currentLines)-excess]
		c.origLen -= excess
		c.propLen -= excess
	}
	c.hunks = append(c.hunks, diffHunk{
		origStart: c.origStart,
		origLen:   c.origLen,
		propStart: c.propStart,
		propLen:   c.propLen,
		lines:     c.currentLines,
	})
	c.currentLines = nil
	c.origLen = 0
	c.propLen = 0
	c.inHunk = false
}

func hasUpcomingChanges(script []editItem, startIdx, maxLookahead int) bool {
	limit := min(len(script), startIdx+maxLookahead+1)
	for k := startIdx; k < limit; k++ {
		if script[k].kind != opEqual {
			return true
		}
	}
	return false
}

func buildHunks(script []editItem, contextLines int) []diffHunk {
	collector := newHunkCollector(contextLines)
	for idx, item := range script {
		if item.kind == opEqual {
			collector.handleEqual(script, idx)
		} else {
			collector.handleDifference(script, idx)
		}
	}
	collector.flushHunk()
	return collector.hunks
}
