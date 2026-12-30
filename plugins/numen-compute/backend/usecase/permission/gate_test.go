package permission_test

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/permission"
	gate "github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/permission"
)

var errDiskFull = errors.New("the disk is full")

// memoryStore keeps the decision in memory, or fails each write with err.
type memoryStore struct {
	state permission.State
	err   error
}

func (m *memoryStore) Read() permission.State { return m.state }

func (m *memoryStore) Write(state permission.State) error {
	if m.err != nil {
		return m.err
	}
	m.state = state
	return nil
}

func isOpen(g *gate.Gate) bool {
	_, err := g.Open()
	return err == nil
}

func TestTheGateIsOpenOnlyWhileThePersonAllows(t *testing.T) {
	for kept, want := range map[permission.State]bool{permission.Undecided: false, permission.Allowed: true, permission.Off: false} {
		g := gate.New(&memoryStore{state: kept})
		if isOpen(g) != want || g.GetState() != kept {
			t.Errorf("the gate over %q is open: %v with the state %q, want open: %v", kept, isOpen(g), g.GetState(), want)
		}
		if _, err := g.Open(); !want && !errors.Is(err, permission.ErrNotAllowed) {
			t.Errorf("the closed gate answered %v, want %v", err, permission.ErrNotAllowed)
		}
	}
}

func TestSetStateStoresTheDecisionAndOffEndsRunningRequests(t *testing.T) {
	store := &memoryStore{state: permission.Undecided}
	g := gate.New(store)
	if err := g.SetState(permission.Allowed); err != nil {
		t.Fatal(err)
	}
	withdrawn, err := g.Open()
	if err != nil {
		t.Fatal(err)
	}
	if err := g.SetState(permission.Allowed); err != nil {
		t.Fatal(err)
	}
	select {
	case <-withdrawn:
		t.Fatal("allowing twice ended the running request")
	default:
	}

	if err := g.SetState(permission.Off); err != nil {
		t.Fatal(err)
	}

	select {
	case <-withdrawn:
	default:
		t.Error("the running request was not told that the permission is withdrawn")
	}
	if isOpen(g) || gate.New(store).GetState() != permission.Off {
		t.Errorf("after the withdrawal the gate is open: %v and keeps %q", isOpen(g), store.state)
	}
	if err := g.SetState(permission.Allowed); err != nil || !isOpen(g) {
		t.Errorf("allowing again answered %v and left the gate open: %v", err, isOpen(g))
	}
}

func TestAPermissionThatIsNotStoredIsNotGranted(t *testing.T) {
	g := gate.New(&memoryStore{state: permission.Undecided, err: errDiskFull})

	if err := g.SetState(permission.Allowed); !errors.Is(err, errDiskFull) || g.GetState() != permission.Undecided {
		t.Errorf("SetState answered %v and left %q, want the failure and no decision", err, g.GetState())
	}
}

func TestOffClosesTheGateEvenWhenItIsNotStored(t *testing.T) {
	g := gate.New(&memoryStore{state: permission.Allowed, err: errDiskFull})

	if err := g.SetState(permission.Off); !errors.Is(err, errDiskFull) || isOpen(g) {
		t.Errorf("SetState answered %v and left the gate open: %v, want the failure and a closed gate", err, isOpen(g))
	}
}

func TestOnlyAllowedAndOffAreDecisions(t *testing.T) {
	g := gate.New(&memoryStore{state: permission.Allowed})

	for _, state := range []permission.State{permission.Undecided, "", "yes"} {
		if err := g.SetState(state); !errors.Is(err, permission.ErrNotADecision) || !isOpen(g) {
			t.Errorf("SetState(%q) answered %v and left the gate open: %v", state, err, isOpen(g))
		}
	}
}

func TestAnOpenGateNeedsNoDecision(t *testing.T) {
	if g := gate.NewOpen(); !isOpen(g) || g.GetState() != permission.Allowed {
		t.Errorf("the gate of an app that asks nothing is %q", g.GetState())
	}
}
