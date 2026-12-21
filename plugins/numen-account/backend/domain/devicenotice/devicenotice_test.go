package devicenotice

import (
	"testing"
	"time"
	"unicode/utf8"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/shared/identity"
)

func TestForkNotice_FitsTheTextLimitOfAHealthItemWithTheLongestDate(t *testing.T) {
	t.Parallel()
	text := GetForkNotice(time.Date(2026, time.September, 30, 0, 0, 0, 0, time.UTC))
	if got := utf8.RuneCountInString(text); got > health.MaxTextLength {
		t.Errorf("the fork notice has %d characters, want at most %d: %q", got, health.MaxTextLength, text)
	}
}

func TestSightings_KeepTheFirstLookOfAFork(t *testing.T) {
	t.Parallel()
	fork := identity.Fork{ID: [32]byte{1}, Voided: 1}
	first := time.Date(2026, time.November, 24, 12, 0, 0, 0, time.UTC)
	var sightings Sightings
	sightings.Load(nil)

	seen, isChanged := sightings.Record(first, []identity.Fork{fork})
	again, isChangedAgain := sightings.Record(first.Add(time.Hour), []identity.Fork{fork})

	if !isChanged || seen[GetForkKey(fork)] != first.Unix() {
		t.Errorf("first Record = %v, %t; want the fork at the first look, changed", seen, isChanged)
	}
	if isChangedAgain || again[GetForkKey(fork)] != first.Unix() {
		t.Errorf("second Record = %v, %t; want the first look kept, unchanged", again, isChangedAgain)
	}
}

func TestListNotices_RaisesTheNoticeOfAForkUntilTheLastNanosecondOfTheCoolingOffTime(t *testing.T) {
	t.Parallel()
	sighted := time.Date(2026, time.November, 24, 12, 0, 0, 0, time.UTC)
	seen := map[string]int64{forkKeyPrefix + "ab": sighted.Unix(), "0123": sighted.Unix()}

	last := ListNotices(sighted.Add(identity.CoolingOff-time.Nanosecond), seen)
	after := ListNotices(sighted.Add(identity.CoolingOff), seen)

	if len(last) != 1 || last[0] != GetForkNotice(sighted) || len(after) != 0 {
		t.Errorf("notices at the last nanosecond %q and at the end %q, want the fork, then none", last, after)
	}
}
