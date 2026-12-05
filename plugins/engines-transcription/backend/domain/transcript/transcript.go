// Package transcript is what a model heard in a recording: its cues, and the state of a
// transcription that has not ended.
//
// It is pure: no filesystem, no clock, no model.
package transcript

import (
	"strconv"
	"strings"
)

// Cue is one stretch of speech: the words, and the milliseconds of the recording it spans.
type Cue struct {
	Text string
	From int
	To   int
}

// FormatTimestamp is a millisecond as hours, minutes, seconds and thousandths.
func FormatTimestamp(ms int) string {
	ms = max(ms, 0)
	h, m, s, f := ms/3600000, (ms/60000)%60, (ms/1000)%60, ms%1000
	var b strings.Builder
	if h < 10 {
		b.WriteByte('0')
	}
	b.WriteString(strconv.Itoa(h))
	for _, part := range []int{m, s} {
		b.WriteByte(':')
		b.WriteByte(byte('0' + part/10))
		b.WriteByte(byte('0' + part%10))
	}
	b.WriteByte('.')
	b.WriteString(strconv.Itoa(1000 + f)[1:])
	return b.String()
}
