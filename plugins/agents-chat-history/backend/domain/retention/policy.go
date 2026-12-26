// Package retention computes chat expiry from the last message in UTC.
package retention

import (
	"errors"
	"time"
)

// ErrInvalidPolicy identifies an unsupported unit or a nonpositive finite period.
var ErrInvalidPolicy = errors.New("invalid chat retention policy")

const months = "months"

const (
	shortestMonth = 28
	longestMonth  = 31
)

// Policy is a retention period. Its zero value keeps every chat.
type Policy struct {
	unit  string
	count int
}

// ReadPolicy validates the settings together. An unset unit uses the default.
func ReadPolicy(unit string, count int) (Policy, error) {
	switch unit {
	case "", "forever":
		return Policy{}, nil
	case "days", months:
		if count > 0 {
			return Policy{unit: unit, count: count}, nil
		}
	}
	return Policy{}, ErrInvalidPolicy
}

// GetSetting returns the confirmed unit and count for persistence.
func (p Policy) GetSetting() (string, int) {
	if p.count == 0 {
		return "forever", 0
	}
	return p.unit, p.count
}

// IsShorterThan reports whether the policy can expire a chat that current still keeps.
// Days and months are compared by the longest and the shortest month.
func (p Policy) IsShorterThan(current Policy) bool {
	switch {
	case p.count == 0:
		return false
	case current.count == 0:
		return true
	case p.unit == current.unit:
		return p.count < current.count
	case p.unit == months:
		return p.count < ceilDivide(current.count, shortestMonth)
	default:
		return current.count > p.count/longestMonth
	}
}

func ceilDivide(value, by int) int {
	return value/by + min(value%by, 1)
}

// GetExpiry returns the deadline within the archive's RFC 3339 date range.
func (p Policy) GetExpiry(lastMessageAt time.Time) (time.Time, bool) {
	if p.count == 0 || lastMessageAt.IsZero() {
		return time.Time{}, false
	}
	last := lastMessageAt.UTC()
	// A period longer than the entire date range cannot expire within it.
	const years = 10000
	if p.unit == "days" && p.count > years*366 || p.unit == months && p.count > years*12 {
		return time.Time{}, false
	}
	expiry := last.AddDate(0, 0, p.count)
	if p.unit == months {
		expiry = addMonths(last, p.count)
	}
	if expiry.Year() >= years {
		return time.Time{}, false
	}
	return expiry, true
}

func addMonths(last time.Time, count int) time.Time {
	year, month, day := last.Date()
	target := month + time.Month(count)
	end := time.Date(year, target+1, 0, 0, 0, 0, 0, time.UTC)
	return time.Date(end.Year(), end.Month(), min(day, end.Day()),
		last.Hour(), last.Minute(), last.Second(), last.Nanosecond(), time.UTC)
}

// IsExpired reports whether an idle chat has reached its deadline.
func (p Policy) IsExpired(lastMessageAt, now time.Time, isActive bool) bool {
	if isActive {
		return false
	}
	expiry, hasExpiry := p.GetExpiry(lastMessageAt)
	return hasExpiry && !now.Before(expiry)
}
