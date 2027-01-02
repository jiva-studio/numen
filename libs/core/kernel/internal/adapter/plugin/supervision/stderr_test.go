package supervision

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/lifecycle"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
)

const (
	startDetailRunes  = 2000
	healthDetailRunes = 500
)

func getLinesWithin(t *testing.T, tail *stderrTail, wait, within time.Duration) []string {
	t.Helper()
	got := make(chan []string, 1)
	go func() { got <- tail.getLines(wait) }()
	timer := time.NewTimer(within)
	defer timer.Stop()
	select {
	case lines := <-got:
		return lines
	case <-timer.C:
		t.Fatalf("getLines(%v) did not return within %v", wait, within)
		return nil
	}
}

func createSteps(count int) []string {
	steps := make([]string, 0, count)
	for step := 1; step <= count; step++ {
		steps = append(steps, fmt.Sprintf("step-%02d", step))
	}
	return steps
}

func TestTheTailKeepsTheLastTenLines(t *testing.T) {
	tail := newStderrTail(stderrTailLines, testsupport.NewClock().StartTimer)
	steps := createSteps(12)
	for _, step := range steps {
		tail.add(step)
	}
	tail.finish()

	if got := getLinesWithin(t, tail, time.Hour, 10*time.Second); !slices.Equal(got, steps[2:]) {
		t.Fatalf("lines = %q, want %q", got, steps[2:])
	}
}

func TestTheTailReturnsTheLinesOnceTheOutputEnds(t *testing.T) {
	tail := newStderrTail(stderrTailLines, testsupport.NewClock().StartTimer)
	tail.add("loading model kestrel-small")
	tail.add("error: model file kestrel-small.bin is missing")
	tail.finish()

	got := getLinesWithin(t, tail, time.Hour, 10*time.Second)
	if want := []string{"loading model kestrel-small", "error: model file kestrel-small.bin is missing"}; !slices.Equal(got, want) {
		t.Fatalf("lines = %q, want %q", got, want)
	}
}

func TestTheTailReturnsTheLinesReadSoFarWhenTheOutputStaysOpen(t *testing.T) {
	clock := testsupport.NewClock()
	tail := newStderrTail(stderrTailLines, clock.StartTimer)
	tail.add("loading model kestrel-small")

	returned := make(chan []string, 1)
	go func() { returned <- tail.getLines(stderrDrainWait) }()
	deadline := time.NewTimer(10 * time.Second)
	defer deadline.Stop()
	var got []string
	for got == nil {
		select {
		case got = <-returned:
		case <-deadline.C:
			t.Fatalf("getLines(%v) did not return after the clock moved past the wait", stderrDrainWait)
		case <-time.After(time.Millisecond):
			clock.Advance(stderrDrainWait)
		}
	}
	if want := []string{"loading model kestrel-small"}; !slices.Equal(got, want) {
		t.Fatalf("lines = %q, want %q", got, want)
	}
}

func TestALaunchWithoutATailHasNoLines(t *testing.T) {
	var tail *stderrTail
	if got := getLinesWithin(t, tail, time.Hour, 10*time.Second); len(got) != 0 {
		t.Fatalf("lines = %q, want none", got)
	}
	cause := errors.New("launch plugin org.example.sample: exec format error")
	if got := addStderrLines(cause, nil); !errors.Is(got, cause) || got.Error() != cause.Error() || errors.Unwrap(got) != nil {
		t.Fatalf("addStderrLines(cause, nil) = %v, want the cause unwrapped", got)
	}
}

func TestTheLinesErrorKeepsTheTextAndIdentityOfItsCause(t *testing.T) {
	cause := fmt.Errorf("handshake plugin org.example.sample: %w", transport.ErrHandshakeTimeout)

	err := addStderrLines(cause, []string{"loading model kestrel-small"})

	if !errors.Is(err, transport.ErrHandshakeTimeout) {
		t.Fatalf("errors.Is(%v, ErrHandshakeTimeout) = false, want true", err)
	}
	if err.Error() != cause.Error() {
		t.Fatalf("Error() = %q, want %q", err.Error(), cause.Error())
	}
	if got, want := lifecycle.DescribeFailure(err), lifecycle.DescribeFailure(cause); got != want {
		t.Fatalf("reason = %q, want %q", got, want)
	}
	if got, want := createStartDetail(err), cause.Error()+"\n\nloading model kestrel-small"; got != want {
		t.Fatalf("detail = %q, want %q", got, want)
	}
}

func TestTheStartDetailOfAFailureWithoutLinesIsTheErrorWithinTheHealthLimit(t *testing.T) {
	short := errors.New("launch plugin org.example.sample: exec format error")
	if got := createStartDetail(short); got != short.Error() {
		t.Fatalf("detail = %q, want %q", got, short.Error())
	}

	long := errors.New(strings.Repeat("ж", healthDetailRunes+100))
	if got, want := createStartDetail(long), strings.Repeat("ж", healthDetailRunes); got != want {
		t.Fatalf("detail has %d runes, want the first %d of the error", len([]rune(got)), healthDetailRunes)
	}
}

func createLongLines(count, runes int, fill string) []string {
	lines := make([]string, 0, count)
	for index := 1; index <= count; index++ {
		head := fmt.Sprintf("line-%02d ", index)
		lines = append(lines, head+strings.Repeat(fill, runes-len(head)))
	}
	return lines
}

func TestStartDetailReservesSpaceForTheSeparatorAndNewestRune(t *testing.T) {
	for _, tc := range []struct {
		room int
		want string
	}{
		{1, ""},
		{2, "\n\n…字"},
		{3, "\n\n語語字"},
	} {
		cause := strings.Repeat("e", startDetailRunes-2-tc.room)
		got := fitStartDetail(cause, []string{"older", "語語字"})
		if got != cause+tc.want {
			t.Errorf("room = %d, suffix = %q, want %q", tc.room, strings.TrimPrefix(got, cause), tc.want)
		}
	}
}

func TestStartDetailCountsSeparatorsAtTheExactLimit(t *testing.T) {
	cause := strings.Repeat("x", startDetailRunes-5)
	if got := fitStartDetail(cause, []string{"a", "b"}); got != cause+"\n\na\nb" {
		t.Errorf("exact fit = %q", strings.TrimPrefix(got, cause))
	}
	if got := fitStartDetail(cause+"x", []string{"a", "b"}); got != cause+"x\n\nb" {
		t.Errorf("one rune short = %q", strings.TrimPrefix(got, cause))
	}
	if got := fitStartDetail("error", nil); got != "error" {
		t.Errorf("detail without lines = %q", got)
	}
}

func TestTheStartDetailKeepsTheErrorAndTheNewestLinesWithinTheLimit(t *testing.T) {
	asciiCause := strings.Repeat("e", 98)
	cyrillicCause := strings.Repeat("е", 98)
	asciiLines := createLongLines(10, 299, "x")
	cyrillicLines := createLongLines(10, 299, "ж")
	asciiLong := strings.Repeat("x", 1000) + strings.Repeat("y", 1000)
	wideLong := strings.Repeat("語", 1000) + strings.Repeat("字", 1000)
	cases := []struct {
		name  string
		cause string
		lines []string
		want  string
	}{
		{
			name:  "everything fits",
			cause: "handshake plugin org.example.sample: invalid or missing handshake from plugin process",
			lines: []string{"loading model kestrel-small", "error: model file kestrel-small.bin is missing"},
			want:  "handshake plugin org.example.sample: invalid or missing handshake from plugin process\n\nloading model kestrel-small\nerror: model file kestrel-small.bin is missing",
		},
		{
			name:  "the oldest lines are dropped",
			cause: asciiCause,
			lines: asciiLines,
			want:  asciiCause + "\n\n" + strings.Join(asciiLines[4:], "\n"),
		},
		{
			name:  "the oldest lines of multi-byte runes are dropped by runes",
			cause: cyrillicCause,
			lines: cyrillicLines,
			want:  cyrillicCause + "\n\n" + strings.Join(cyrillicLines[4:], "\n"),
		},
		{
			name:  "the newest line alone is too long",
			cause: asciiCause,
			lines: []string{"loading model kestrel-small", asciiLong},
			want:  asciiCause + "\n\n…" + asciiLong[len(asciiLong)-1899:],
		},
		{
			name:  "the newest line of multi-byte runes alone is too long",
			cause: cyrillicCause,
			lines: []string{"loading model kestrel-small", wideLong},
			want:  cyrillicCause + "\n\n…" + string([]rune(wideLong)[2000-1899:]),
		},
		{
			name:  "the error alone reaches the limit",
			cause: strings.Repeat("е", startDetailRunes+500),
			lines: []string{"loading model kestrel-small"},
			want:  strings.Repeat("е", startDetailRunes),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := fitStartDetail(tc.cause, tc.lines)
			if runes := len([]rune(got)); runes > startDetailRunes {
				t.Fatalf("detail has %d runes, want at most %d", runes, startDetailRunes)
			}
			if got != tc.want {
				t.Fatalf("detail = %q, want %q", got, tc.want)
			}
		})
	}
}
