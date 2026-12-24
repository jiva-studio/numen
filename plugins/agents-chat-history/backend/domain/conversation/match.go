package conversation

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	maxQueryLength   = 128
	contextLength    = 63
	maxExcerptLength = maxQueryLength + 2*contextLength + 2
)

// Matcher holds the folded query and the trailing context of one segmented answer.
type Matcher struct {
	query  string
	length int
	tail   string
}

func NewMatcher(query string) (Matcher, error) {
	query = strings.TrimSpace(query)
	length := utf8.RuneCountInString(query)
	if length > maxQueryLength || !utf8.ValidString(query) {
		return Matcher{}, ErrInvalid
	}
	return Matcher{query: strings.Map(getFoldedRune, query), length: length, tail: ""}, nil
}

func getFoldedRune(value rune) rune {
	lowest := value
	for next := unicode.SimpleFold(value); next != value; next = unicode.SimpleFold(next) {
		lowest = min(lowest, next)
	}
	return lowest
}

func (m *Matcher) IsEmpty() bool {
	return m.length == 0
}

func (m *Matcher) HasMatch(text string) bool {
	return strings.Contains(strings.Map(getFoldedRune, text), m.query)
}

// ReadPart returns the first match once the right context is available.
func (m *Matcher) ReadPart(part string, isLast bool) string {
	text := m.tail + part
	folded := strings.Map(getFoldedRune, text)
	index := strings.Index(folded, m.query)
	if index >= 0 {
		start := utf8.RuneCountInString(folded[:index])
		end := start + m.length
		if isLast || utf8.RuneCountInString(folded[index:]) > m.length+contextLength {
			return getExcerpt([]rune(text), start, end)
		}
	}
	if !isLast {
		m.tail = getTail(text)
	}
	return ""
}

func getTail(text string) string {
	offset := len(text)
	for range maxExcerptLength {
		if offset == 0 {
			break
		}
		_, size := utf8.DecodeLastRuneInString(text[:offset])
		offset -= size
	}
	return strings.Clone(text[offset:])
}

func getExcerpt(text []rune, start, end int) string {
	from := max(0, start-contextLength)
	to := min(len(text), end+contextLength)
	excerpt := string(text[from:to])
	if from > 0 {
		excerpt = "…" + excerpt
	}
	if to < len(text) {
		excerpt += "…"
	}
	return excerpt
}

// GetQuestionExcerpt gives a title match the context of the latest question.
func GetQuestionExcerpt(question string) string {
	text := []rune(strings.TrimSpace(question))
	if len(text) > maxExcerptLength {
		return string(text[:maxExcerptLength-1]) + "…"
	}
	return string(text)
}
