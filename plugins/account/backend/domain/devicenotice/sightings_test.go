package devicenotice

import (
	"crypto/rand"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/identity"
)

// newChainOfDevices returns a chain where the recovery words added the first device and the first device added the others.
func newChainOfDevices(t *testing.T, names ...string) notifyChain {
	t.Helper()
	c := newNotifyChain(t, names...)
	c.add(t, c.recovery, names[0])
	for _, name := range names[1:] {
		c.add(t, c.devices[names[0]], name)
	}
	return c
}

func TestSightings_TakeTheTimeOfTheLookForNewEntriesOnceARecordExists(t *testing.T) {
	t.Parallel()
	c := newChainOfDevices(t, "A", "B")
	now := c.at.Add(time.Hour)
	var sightings Sightings
	sightings.Load(map[string]int64{}, nil)

	seen, isChanged := sightings.Record(c.chain, now, nil)

	for id, at := range seen {
		if at != now.Unix() {
			t.Errorf("entry %s seen at %d, want the time of the look %d", id, at, now.Unix())
		}
	}
	if !isChanged || len(seen) != 1 {
		t.Errorf("Record = %v, %v; want the one entry, changed", seen, isChanged)
	}
}

func TestSightings_RecordEveryEntryNotSeenBefore(t *testing.T) {
	t.Parallel()
	c := newChainOfDevices(t, "A", "B", "C", "D", "E", "F")
	known := signedTimes(c.chain)
	for id := range known {
		delete(known, id)
		break
	}
	for range 20 {
		var sightings Sightings
		sightings.Load(maps.Clone(known), nil)

		seen, _ := sightings.Record(c.chain, c.at.Add(time.Hour), nil)

		if len(seen) != 5 {
			t.Fatalf("Record noted %d entries, want all 5", len(seen))
		}
	}
}

func TestListNotices_RaisesNoNoticeOfARemovalSeenLongAgo(t *testing.T) {
	t.Parallel()
	words, err := identity.NewRecoveryWords(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	recovery, err := words.DeriveRecoveryKey()
	if err != nil {
		t.Fatal(err)
	}
	keys, err := identity.NewAccountKeys(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, time.November, 24, 12, 0, 0, 0, time.UTC)
	chain, err := identity.NewChain(recovery, keys, at)
	if err != nil {
		t.Fatal(err)
	}
	devices := map[string]identity.DeviceKey{}
	for _, name := range []string{"A", "B", "C"} {
		device, err := identity.NewDeviceKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		devices[name] = device
		if chain, err = chain.AppendDevice(recovery, device.Public(), name, at); err != nil {
			t.Fatal(err)
		}
	}
	if chain, _, err = chain.RevokeDevice(devices["B"], keys, devices["C"].Public().Sign, nil, rand.Reader, at); err != nil {
		t.Fatal(err)
	}
	seen := signedTimes(chain)

	recent := ListNotices(chain, devices["A"].Public().Sign, at.Add(time.Hour), seen)
	old := ListNotices(chain, devices["A"].Public().Sign, at.Add(identity.CoolingOff+time.Hour), seen)

	if len(recent) != 1 || !strings.Contains(recent[0], "removed another device") || len(old) != 0 {
		t.Errorf("notices an hour after the removal %q and after the cooling-off time %q, want the removal, then none", recent, old)
	}
}

func TestListNotices_RaisesTheNoticeOfAnAdditionAndOfAForkUntilTheLastNanosecondOfTheCoolingOffTime(t *testing.T) {
	t.Parallel()
	c := newNotifyChain(t, "A", "B", "C")
	c.add(t, c.recovery, "A")
	c.add(t, c.recovery, "B")
	c.add(t, c.devices["B"], "C")
	seen := signedTimes(c.chain)
	sighted := c.at.Add(time.Minute)
	for id := range seen {
		seen[id] = sighted.Unix()
	}
	seen[forkKeyPrefix+"ab"] = sighted.Unix()

	got := ListNotices(c.chain, c.getSign("A"), sighted.Add(identity.CoolingOff-time.Nanosecond), seen)

	if len(got) != 2 {
		t.Errorf("notices at the last nanosecond = %q, want the addition and the fork", got)
	}
}
