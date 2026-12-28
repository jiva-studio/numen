package shareinvite

import (
	"context"
	"errors"
	"testing"
	"time"

	domainshare "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
)

// fakeChooser records the choice of Numen Sync and how many relay messages were sent when it came.
type fakeChooser struct {
	relay     *unitRelay
	calls     int
	sentFirst int
	err       error
}

func (f *fakeChooser) Execute(context.Context) error {
	f.calls++
	f.relay.mu.Lock()
	f.sentFirst = len(f.relay.sendCalls)
	f.relay.mu.Unlock()
	return f.err
}

func TestJoin_ChoosesNumenSyncBeforeItAsksTheOwner(t *testing.T) {
	t.Parallel()
	owner, reader := newUnitPerson(t), newUnitPerson(t)
	env := newUnitEnv(reader)
	choice := &fakeChooser{relay: env.relay}
	env.deps.Choose = choice
	link, _, _ := buildValidShareLink(t, [idSize]byte{9, 9, 9, 9}, env.deps.Server, "Food", owner.fingerprint, env.clock.now.Add(time.Hour))

	if _, err := NewJoin(env.deps, env.hub, ignoreWarning).Execute(t.Context(), link, "Laptop"); err != nil {
		t.Fatal(err)
	}

	if choice.calls != 1 {
		t.Fatalf("Numen Sync was chosen %d times, want once when the reader accepts the invitation", choice.calls)
	}
	if choice.sentFirst != 0 {
		t.Errorf("Numen Sync was chosen after %d messages to the owner, want before the first", choice.sentFirst)
	}
}

func TestJoin_ChoosesNothingForALinkItRefuses(t *testing.T) {
	t.Parallel()
	owner, reader := newUnitPerson(t), newUnitPerson(t)
	env := newUnitEnv(reader)
	choice := &fakeChooser{relay: env.relay}
	env.deps.Choose = choice
	own, _, _ := buildValidShareLink(t, [idSize]byte{8, 8, 8, 8}, env.deps.Server, "Food", reader.fingerprint, env.clock.now.Add(time.Hour))
	expired, _, _ := buildValidShareLink(t, [idSize]byte{7, 7, 7, 7}, env.deps.Server, "Food", owner.fingerprint, env.clock.now.Add(-time.Hour))

	for text, want := range map[string]error{"not-a-link": domainshare.ErrBadLink, own: domainshare.ErrOwnIdentity, expired: domainshare.ErrLinkExpired} {
		if _, err := NewJoin(env.deps, env.hub, ignoreWarning).Execute(t.Context(), text, "Laptop"); !errors.Is(err, want) {
			t.Fatalf("Execute = %v, want %v", err, want)
		}
	}

	if choice.calls != 0 {
		t.Errorf("Numen Sync was chosen %d times, want never for a link that does not work", choice.calls)
	}
}

func TestJoin_SendsNothingWhenTheChoiceFails(t *testing.T) {
	t.Parallel()
	owner, reader := newUnitPerson(t), newUnitPerson(t)
	env := newUnitEnv(reader)
	failure := errors.New("the choice could not be written")
	env.deps.Choose = &fakeChooser{relay: env.relay, err: failure}
	link, _, _ := buildValidShareLink(t, [idSize]byte{6, 6, 6, 6}, env.deps.Server, "Food", owner.fingerprint, env.clock.now.Add(time.Hour))

	if _, err := NewJoin(env.deps, env.hub, ignoreWarning).Execute(t.Context(), link, "Laptop"); !errors.Is(err, failure) {
		t.Fatalf("Execute = %v, want %v", err, failure)
	}

	if len(env.relay.sendCalls) != 0 {
		t.Errorf("the relay got %d messages, want none", len(env.relay.sendCalls))
	}
}
