package backup_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/usecase/backup"
)

type identity struct{ err error }

func (i identity) GetPublicIdentity(context.Context) (session.Identity, error) {
	return session.Identity{AccountFingerprint: "acct-1"}, i.err
}

func (identity) SignAsDevice(context.Context, []byte) ([]byte, error) { return nil, nil }

// record is the backup record of the server: the first mark stays.
type record struct {
	at    time.Time
	now   time.Time
	calls int
}

func (r *record) GetBackedUpAt(context.Context) (time.Time, error) {
	r.calls++
	return r.at, nil
}

func (r *record) MarkBackedUp(context.Context) (time.Time, error) {
	r.calls++
	if r.at.IsZero() {
		r.at = r.now
	}
	return r.at, nil
}

func TestMarkBackedUp_KeepsTheTimeOfTheFirstBackup(t *testing.T) {
	t.Parallel()
	first := time.Date(2026, time.December, 1, 9, 0, 0, 0, time.UTC)
	server := &record{now: first}
	deps := backup.Deps{Identity: identity{}, Backups: server}

	if _, err := backup.NewMarkBackedUp(deps).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	server.now = first.Add(24 * time.Hour)
	again, err := backup.NewMarkBackedUp(deps).Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	read, err := backup.NewReadBackup(deps).Execute(t.Context())
	if err != nil || !read.Equal(first) || !again.Equal(first) {
		t.Errorf("read %v, marked again %v, %v; want the time of the first backup", read, again, err)
	}
}

func TestReadBackup_AsksTheServerNothingWithoutAnIdentity(t *testing.T) {
	t.Parallel()
	server := &record{}

	_, err := backup.NewReadBackup(backup.Deps{Identity: identity{err: session.ErrNoIdentity}, Backups: server}).Execute(t.Context())

	if !errors.Is(err, session.ErrNoIdentity) || server.calls != 0 {
		t.Errorf("ReadBackup = %v with %d calls, want ErrNoIdentity and no call", err, server.calls)
	}
}

func TestMarkBackedUp_AsksTheServerNothingWithoutAnIdentity(t *testing.T) {
	t.Parallel()
	server := &record{now: time.Date(2026, time.December, 1, 9, 0, 0, 0, time.UTC)}

	at, err := backup.NewMarkBackedUp(backup.Deps{Identity: identity{err: session.ErrNoIdentity}, Backups: server}).Execute(t.Context())

	if !errors.Is(err, session.ErrNoIdentity) || server.calls != 0 || !at.IsZero() {
		t.Errorf("MarkBackedUp = %v, %v with %d calls, want ErrNoIdentity, no time and no call", at, err, server.calls)
	}
}
