package retention

import (
	"errors"
	"math"
	"testing"
	"time"
)

func TestReadPolicyRejectsInvalidPeriods(t *testing.T) {
	for _, period := range []struct {
		unit  string
		count int
	}{
		{"days", 0},
		{"days", -1},
		{"months", 0},
		{"months", -1},
		{"weeks", 1},
	} {
		_, err := ReadPolicy(period.unit, period.count)
		if !errors.Is(err, ErrInvalidPolicy) {
			t.Errorf("read %d %s: got %v, want ErrInvalidPolicy", period.count, period.unit, err)
		}
	}
}

func TestGetExpiryUsesUTCCalendar(t *testing.T) {
	for _, test := range []struct {
		name  string
		unit  string
		count int
		last  string
		want  string
	}{
		{"day across clock change", "days", 1, "2025-03-30T01:30:00+01:00", "2025-03-31T00:30:00Z"},
		{"days beyond duration range", "days", 365000, "2000-01-01T00:00:00Z", "2999-05-03T00:00:00Z"},
		{"non-leap February", "months", 1, "2025-01-31T18:24:00.123456789Z", "2025-02-28T18:24:00.123456789Z"},
		{"leap February", "months", 1, "2024-01-31T12:00:00Z", "2024-02-29T12:00:00Z"},
		{"original day after February", "months", 2, "2025-01-31T12:00:00Z", "2025-03-31T12:00:00Z"},
		{"year boundary", "months", 2, "2024-12-31T12:00:00Z", "2025-02-28T12:00:00Z"},
		{"UTC date before month addition", "months", 1, "2025-03-01T00:30:00+02:00", "2025-03-28T22:30:00Z"},
		{"century of months", "months", 1200, "2000-02-29T12:00:00Z", "2100-02-28T12:00:00Z"},
		{"last day of the date range", "days", 1, "9999-12-30T12:00:00Z", "9999-12-31T12:00:00Z"},
	} {
		t.Run(test.name, func(t *testing.T) {
			policy := readTestPolicy(t, test.unit, test.count)
			last := parseTime(t, test.last)
			want := parseTime(t, test.want)
			expiry, hasExpiry := policy.GetExpiry(last)
			if !hasExpiry || expiry != want {
				t.Fatalf("got expiry %v, want %v", expiry, want)
			}
			if policy.IsExpired(last, want.Add(-time.Nanosecond), false) {
				t.Fatal("expired before the deadline")
			}
			if !policy.IsExpired(last, want, false) {
				t.Fatal("still available at the deadline")
			}
		})
	}
}

func TestIsExpiredProtectsActiveRunUntilSettlement(t *testing.T) {
	policy := readTestPolicy(t, "days", 1)
	last := parseTime(t, "2025-03-01T12:00:00Z")
	now := parseTime(t, "2025-03-03T12:00:00Z")
	if policy.IsExpired(last, now, true) {
		t.Fatal("expired during an active reply")
	}
	if !policy.IsExpired(last, now, false) {
		t.Fatal("missed expiry after settlement")
	}
	if policy.IsExpired(now, now, false) {
		t.Fatal("expired after a new message")
	}
}

func TestGetExpirySkipsChatsWithoutADeadline(t *testing.T) {
	last := parseTime(t, "2025-01-31T00:00:00Z")
	now := parseTime(t, "9999-12-31T23:59:59Z")
	for _, policy := range []Policy{
		{},
		readTestPolicy(t, "", 0),
		readTestPolicy(t, "forever", 1),
		readTestPolicy(t, "days", math.MaxInt),
		readTestPolicy(t, "months", math.MaxInt),
		readTestPolicy(t, "months", 100000),
	} {
		if _, hasExpiry := policy.GetExpiry(last); hasExpiry || policy.IsExpired(last, now, false) {
			t.Errorf("unexpected deadline for %+v", policy)
		}
	}
	if readTestPolicy(t, "days", 1).IsExpired(time.Time{}, now, false) {
		t.Fatal("expired a chat with no message date")
	}
	if expiry, hasExpiry := readTestPolicy(t, "days", 1).GetExpiry(now); hasExpiry {
		t.Errorf("got expiry %v past the last day of the date range", expiry)
	}
}

func TestGetExpiryLimitsThePeriodToTheDateRange(t *testing.T) {
	// The chat starts one period before the deadline, so only the length of the period can rule the deadline out.
	deadline := parseTime(t, "9999-12-01T00:00:00Z")
	for _, longest := range []struct {
		unit  string
		count int
		start func(count int) time.Time
	}{
		{"days", 3660000, func(count int) time.Time { return deadline.AddDate(0, 0, -count) }},
		{"months", 120000, func(count int) time.Time { return deadline.AddDate(0, -count, 0) }},
	} {
		t.Run(longest.unit, func(t *testing.T) {
			policy := readTestPolicy(t, longest.unit, longest.count)
			if expiry, hasExpiry := policy.GetExpiry(longest.start(longest.count)); !hasExpiry || expiry != deadline {
				t.Errorf("longest period: got expiry %v, %t, want %v", expiry, hasExpiry, deadline)
			}
			over := longest.count + 1
			if expiry, hasExpiry := readTestPolicy(t, longest.unit, over).GetExpiry(longest.start(over)); hasExpiry {
				t.Errorf("one past the longest period: got expiry %v, want none", expiry)
			}
		})
	}
}

func readTestPolicy(t *testing.T, unit string, count int) Policy {
	t.Helper()
	policy, err := ReadPolicy(unit, count)
	if err != nil {
		t.Fatal(err)
	}
	return policy
}

func parseTime(t *testing.T, value string) time.Time {
	t.Helper()
	date, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		t.Fatal(err)
	}
	return date
}
