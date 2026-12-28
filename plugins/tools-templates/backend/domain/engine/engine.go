// Package engine is what a template asks and gives: the data it reads, the fields it asks, the text it makes and
// the reasons it fails.
package engine

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
	"unicode"
)

// MaxOutput is the most bytes a template may write.
const MaxOutput = 1 << 20

const (
	// KindText is a field that asks for a line of text.
	KindText = "text"
	// KindSelect is a field that asks for one of its options.
	KindSelect = "select"
)

var (
	// ErrTemplate is a template that does not parse or does not run.
	ErrTemplate = errors.New("invalid template")

	// ErrNotAnOption is a value given for a select field that is none of its options.
	ErrNotAnOption = errors.New("not one of the options")

	// ErrOutputTooLarge is a template that writes more than MaxOutput bytes.
	ErrOutputTooLarge = errors.New("the template writes too much text")

	// ErrTooSlow is a template that does not finish in time.
	ErrTooSlow = errors.New("the template runs too long")
)

// OptionError is an ErrNotAnOption with the value, and the label and the options of the field.
type OptionError struct {
	Value   string
	Label   string
	Options []string
}

func (e *OptionError) Error() string {
	return fmt.Sprintf("%q is %v of %q: %s", e.Value, ErrNotAnOption, e.Label, strings.Join(e.Options, ", "))
}

func (e *OptionError) Unwrap() error { return ErrNotAnOption }

// Data is what a template reads: the name, folder and id of the new note, the instant of the call, the random source of its uuids and the values of its fields.
type Data struct {
	Title   string
	Folder  string
	ID      string
	Now     time.Time
	Entropy io.Reader
	Values  map[string]string
}

// Result is the text after rendering.
type Result struct {
	Text string
}

// Field is a question a template asks before it is rendered.
type Field struct {
	Kind    string
	Label   string
	Options []string
	Default string
}

// ResolveValues returns the value of each field: the one given, else the default. A text is kept on one line, and a
// value of a select field that is none of its options is an error.
func ResolveValues(fields []Field, given map[string]string) (map[string]string, error) {
	values := make(map[string]string, len(fields))
	for _, field := range fields {
		value, isGiven := given[field.Label]
		if !isGiven {
			value = field.Default
		}
		switch {
		case field.Kind == KindText:
			value = keepOnOneLine(value)
		case !slices.Contains(field.Options, value):
			return nil, &OptionError{Value: value, Label: field.Label, Options: field.Options}
		}
		values[field.Label] = value
	}
	return values, nil
}

func keepOnOneLine(text string) string {
	clean := strings.Map(func(r rune) rune {
		if isBreak(r) || r == '\t' || !unicode.IsControl(r) {
			return r
		}
		return -1
	}, text)
	return strings.Join(strings.FieldsFunc(clean, isBreak), " ")
}

func isBreak(r rune) bool {
	return r == '\n' || r == '\r' || r == '\u0085' || r == ' ' || r == ' '
}
