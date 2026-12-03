package filter

import (
	"errors"
	"fmt"
	"slices"

	"github.com/jiva-studio/numen/plugins/todos/backend/todo"
)

// ParsePriority returns the priority letter in upper case, or an error when raw is not one letter A to Z.
func ParsePriority(raw string) (string, error) {
	letter, isLetter := NormalizePriority(raw)
	if !isLetter {
		return "", fmt.Errorf("priority %q is not one letter from A to Z", raw)
	}
	return letter, nil
}

// Validate returns the first reason the filter is not one Apply can answer as asked: a status or a due
// filter it does not know, a date that is not a YYYY-MM-DD date, a range bound without the range, or a
// priority that is not an upper case letter. A filter that passes asks what it says.
func (f Filter) Validate() error {
	for _, status := range f.Status {
		if !slices.Contains([]todo.Status{todo.StatusOpen, todo.StatusDone, todo.StatusOther}, status) {
			return fmt.Errorf("status %q is not open, done or other", string(status))
		}
	}
	if err := f.validateDue(); err != nil {
		return err
	}
	for _, letter := range f.Priorities {
		if normal, err := ParsePriority(letter); err != nil || normal != letter {
			return fmt.Errorf("priority %q is not one letter from A to Z", letter)
		}
	}
	return nil
}

func (f Filter) validateDue() error {
	switch f.Due {
	case "", DueAny, DueNone, DueOverdue, DueToday, DueThisWeek, DueNextSevenDays, DueRange:
	default:
		return fmt.Errorf("due %q is not any, none, overdue, today, thisWeek, nextSevenDays or range", string(f.Due))
	}
	if f.Due != DueRange && (f.From != "" || f.To != "") {
		return errors.New("from and to need due range")
	}
	for _, date := range []string{f.From, f.To} {
		if date != "" && !todo.IsDate(date) {
			return fmt.Errorf("%q is not a YYYY-MM-DD date", date)
		}
	}
	return nil
}
