package numbered

import (
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// GetFixedLines parses and validates correction lines from a model reply against a batch.
// Returns validated lines, hasOverflow if a line range extends beyond the batch, and ok indicating overall validity.
func GetFixedLines(batch Batch, reply string, maxDistance float64) (lines []Line, hasOverflow, ok bool) {
	if strings.Contains(reply, Opens) || strings.Contains(reply, Closes) {
		return nil, false, false
	}
	return buildFixedLines(batch, reply, maxDistance, indexBatchLines(batch))
}

func indexBatchLines(batch Batch) map[int]string {
	read := make(map[int]string, len(batch.Lines))
	for _, line := range batch.Lines {
		read[line.Number] = line.Text
	}
	return read
}

func buildFixedLines(batch Batch, reply string, maxDistance float64, read map[int]string) ([]Line, bool, bool) {
	var out []Line
	hasOverflow := false
	claimedLines := make(map[int]bool, len(batch.Lines))
	for _, row := range splitRows(reply) {
		answer, valid := processRow(row, batch, read, claimedLines, maxDistance)
		if !valid {
			return nil, false, false
		}
		if answer.reaches {
			hasOverflow = true
			continue
		}
		if answer.keep {
			out = append(out, answer.line)
		}
	}
	return out, hasOverflow, true
}

// rowAnswer is what a valid row of a reply comes to: the line it corrects, whether the correction is kept and whether
// the row reaches past the batch.
type rowAnswer struct {
	line    Line
	keep    bool
	reaches bool
}

func rejectRow() (rowAnswer, bool) {
	return rowAnswer{line: Line{Number: 0, Last: 0, Text: ""}, keep: false, reaches: false}, false
}

func processRow(row string, batch Batch, read map[int]string, claimedLines map[int]bool, maxDistance float64) (rowAnswer, bool) {
	parts, numbers := readRow(row)
	if !numbers {
		return rejectRow()
	}
	startLine, endLine := parts.start, parts.end
	if endLine > startLine && !batch.IsJoinable {
		return rejectRow()
	}
	was, reaches, matchOk := matchLines(read, startLine, endLine, batch.Last())
	if !matchOk {
		return rejectRow()
	}
	if reaches {
		return rowAnswer{line: Line{Number: 0, Last: 0, Text: ""}, keep: false, reaches: true}, true
	}
	if !claimLines(claimedLines, startLine, endLine) {
		return rejectRow()
	}
	if !isValidRow(row, was, parts.text, parts.barred) {
		return rejectRow()
	}
	if !canKeepCorrection(was, parts.text, startLine, endLine, maxDistance) {
		return rowAnswer{line: Line{Number: 0, Last: 0, Text: ""}, keep: false, reaches: false}, true
	}
	return rowAnswer{line: Line{Number: startLine, Last: endLine, Text: parts.text}, keep: true, reaches: false}, true
}

func matchLines(read map[int]string, startLine, endLine, last int) (joined string, reaches, ok bool) {
	was, named := read[startLine]
	if !named {
		return "", false, false
	}
	for line := startLine + 1; line <= endLine; line++ {
		next, target := read[line]
		if !target {
			if line > last {
				return "", true, true
			}
			return "", false, false
		}
		was += " " + next
	}
	return was, false, true
}

func claimLines(claimedLines map[int]bool, startLine, endLine int) bool {
	for line := startLine; line <= endLine; line++ {
		if claimedLines[line] {
			return false
		}
		claimedLines[line] = true
	}
	return true
}

func isValidRow(row, was, text string, barred bool) bool {
	if !barred && strings.HasPrefix(strings.TrimSpace(was), readLeadingDigits(row)) {
		return false
	}
	if len(extractLetters(text)) == 0 && len(extractLetters(was)) > 0 {
		return false
	}
	return true
}

func canKeepCorrection(was, text string, startLine, endLine int, maxDistance float64) bool {
	if endLine > startLine {
		return true
	}
	if text == strings.TrimSpace(was) {
		return false
	}
	if isPrefixedBySymbols(was, text) {
		return false
	}
	if maxDistance > 0 && EditDistance(was, text) > maxDistance {
		return false
	}
	return true
}

// rowParts is a numbered row taken apart: the first and the last line it names, its text and whether the text
// follows a bar.
type rowParts struct {
	start  int
	end    int
	text   string
	barred bool
}

func readRow(row string) (rowParts, bool) {
	digits := readLeadingDigits(row)
	if digits == "" || len(digits) == len(row) {
		return rowParts{}, false
	}
	startLine, err := strconv.Atoi(digits)
	if err != nil {
		return rowParts{}, false
	}
	rest := row[len(digits):]
	endLine := startLine

	// Hyphenated range indicates multiple lines combined into one.
	if rest[0] == '-' {
		var ok bool
		if endLine, rest, ok = readRowRange(rest, startLine); !ok {
			return rowParts{}, false
		}
	}

	if rest[0] != '|' && rest[0] != ' ' && rest[0] != '\t' {
		return rowParts{}, false
	}
	rest = strings.TrimLeft(rest, " \t")
	barred := strings.HasPrefix(rest, "|")
	return rowParts{start: startLine, end: endLine, text: strings.TrimSpace(strings.TrimPrefix(rest, "|")), barred: barred}, true
}

func readRowRange(rest string, startLine int) (endLine int, remainder string, ok bool) {
	last := readLeadingDigits(rest[1:])
	if last == "" {
		return 0, "", false
	}
	endLine, err := strconv.Atoi(last)
	if err != nil || endLine <= startLine {
		return 0, "", false
	}
	remainder = rest[1+len(last):]
	if remainder == "" {
		return 0, "", false
	}
	return endLine, remainder, true
}

func readLeadingDigits(row string) string {
	digits := 0
	for digits < len(row) && row[digits] >= '0' && row[digits] <= '9' {
		digits++
	}
	return row[:digits]
}

func isPrefixedBySymbols(was, text string) bool {
	was = strings.TrimSpace(was)
	if was == "" || !strings.HasSuffix(text, was) {
		return false
	}
	for _, r := range text[:len(text)-len(was)] {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

func stripFence(reply string) string {
	body := strings.TrimSpace(reply)
	if !strings.HasPrefix(body, "```") {
		return body
	}
	head := strings.IndexByte(body, '\n')
	if head < 0 {
		return ""
	}
	body = body[head+1:]
	if tail := strings.LastIndex(body, "```"); tail >= 0 {
		body = body[:tail]
	}
	return body
}

// EditDistance is the Levenshtein distance between two lines' letters, as a
// share of the longer of them. Two lines of no letters stand nowhere apart.
func EditDistance(a, b string) float64 {
	x, y := extractLetters(a), extractLetters(b)
	long := max(len(y), len(x))
	if long == 0 {
		return 0
	}
	return float64(countEdits(x, y)) / float64(long)
}

func extractLetters(line string) []rune {
	var out []rune
	for _, r := range norm.NFD.String(line) {
		if unicode.Is(unicode.Mn, r) || unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsSymbol(r) {
			continue
		}
		out = append(out, unicode.ToLower(r))
	}
	return out
}

func countEdits(x, y []rune) int {
	row := make([]int, len(y)+1)
	for j := range row {
		row[j] = j
	}
	for i := 1; i <= len(x); i++ {
		last := row[0]
		row[0] = i
		for j := 1; j <= len(y); j++ {
			keep := row[j]
			cost := 1
			if x[i-1] == y[j-1] {
				cost = 0
			}
			row[j] = min(row[j]+1, row[j-1]+1, last+cost)
			last = keep
		}
	}
	return row[len(y)]
}
