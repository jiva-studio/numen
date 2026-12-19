package datafile_test

import (
	"maps"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/cache"
	"github.com/jiva-studio/numen/plugins/account/backend/internal/adapter/datafile"
)

func TestFile_KeepsTheWaitingDeletionsAndTheSightingsAcrossARestart(t *testing.T) {
	t.Setenv(cache.EnvDataDir, t.TempDir())
	before := datafile.New()
	if err := before.GetDeletions("https://account.example").MarkDeletion(t.Context(), "acct-1"); err != nil {
		t.Fatal(err)
	}
	if err := before.WriteEntrySightings(t.Context(), map[string]int64{"entry": 42}); err != nil {
		t.Fatal(err)
	}

	after := datafile.New()

	isPending, err := after.GetDeletions("https://account.example/").IsDeletionPending(t.Context(), "acct-1")
	if err != nil || !isPending {
		t.Errorf("IsDeletionPending = %v, %v; want the deletion still waiting", isPending, err)
	}
	if other, err := after.GetDeletions("https://other.example").IsDeletionPending(t.Context(), "acct-1"); err != nil || other {
		t.Errorf("IsDeletionPending at another server = %v, %v; want false", other, err)
	}
	if seen, err := after.ReadEntrySightings(t.Context()); err != nil || !maps.Equal(seen, map[string]int64{"entry": 42}) {
		t.Errorf("ReadEntrySightings = %v, %v; want the sighting kept", seen, err)
	}
}

func TestFile_ForgetsADeletionOnceItIsCleared(t *testing.T) {
	t.Setenv(cache.EnvDataDir, t.TempDir())
	deletions := datafile.New().GetDeletions("https://account.example")
	if err := deletions.MarkDeletion(t.Context(), "acct-1"); err != nil {
		t.Fatal(err)
	}

	if err := deletions.ClearDeletion(t.Context(), "acct-1"); err != nil {
		t.Fatal(err)
	}

	if isPending, err := datafile.New().GetDeletions("https://account.example").IsDeletionPending(t.Context(), "acct-1"); err != nil || isPending {
		t.Errorf("IsDeletionPending = %v, %v; want false", isPending, err)
	}
}
