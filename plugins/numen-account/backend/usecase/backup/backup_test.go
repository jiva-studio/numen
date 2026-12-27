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

// record answers a read and a mark with a fixed time each.
type record struct {
	readAt   time.Time
	markedAt time.Time
	calls    int
}

func (r *record) GetBackedUpAt(context.Context) (time.Time, error) {
	r.calls++
	return r.readAt, nil
}

func (r *record) MarkBackedUp(context.Context) (time.Time, error) {
	r.calls++
	return r.markedAt, nil
}

func TestBackup_ReturnsTheTimeTheServerAnswers(t *testing.T) {
	t.Parallel()
	readAt := time.Date(2026, time.December, 1, 9, 0, 0, 0, time.UTC)
	markedAt := readAt.Add(24 * time.Hour)
	deps := backup.Deps{Identity: identity{}, Backups: &record{readAt: readAt, markedAt: markedAt}}

	read, readErr := backup.NewReadBackup(deps).Execute(t.Context())
	marked, markErr := backup.NewMarkBackedUp(deps).Execute(t.Context())

	if readErr != nil || !read.Equal(readAt) {
		t.Errorf("ReadBackup = %v, %v; want %v", read, readErr, readAt)
	}
	if markErr != nil || !marked.Equal(markedAt) {
		t.Errorf("MarkBackedUp = %v, %v; want %v", marked, markErr, markedAt)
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
	server := &record{markedAt: time.Date(2026, time.December, 1, 9, 0, 0, 0, time.UTC)}

	at, err := backup.NewMarkBackedUp(backup.Deps{Identity: identity{err: session.ErrNoIdentity}, Backups: server}).Execute(t.Context())

	if !errors.Is(err, session.ErrNoIdentity) || server.calls != 0 || !at.IsZero() {
		t.Errorf("MarkBackedUp = %v, %v with %d calls, want ErrNoIdentity, no time and no call", at, err, server.calls)
	}
}
