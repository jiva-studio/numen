package synctest

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
)

const (
	// FirstVault is the vault of the first computer of a pair, connected as a new synced vault.
	FirstVault domain.VaultID = "Test"
	// SecondVault is the vault of the second computer of a pair, connected to the synced vault of the first.
	SecondVault domain.VaultID = "Copy"
)

type Pair struct {
	Server *stacktest.Server
	Clock  *stacktest.Clock
	A      *Computer
	B      *Computer
}

// NewPair returns the first and the second computer, each with its vault, the second tied to the synced vault of the
// first, which has a key of the epoch the second computer made when it joined.
func NewPair(t *testing.T) *Pair {
	t.Helper()
	clock := stacktest.NewClock(stacktest.GetStart())
	server := stacktest.NewServer(t, clock)
	words := stacktest.NewWords(t)
	a := NewFirstComputer(t, server, clock, string(FirstVault), words)
	a.Connect(t, FirstVault)
	b := NewSecondComputer(t, server, clock, string(SecondVault), words, a)
	a.RotateVaultKeys(t)
	b.ConnectExisting(t, SecondVault, a.Link(t, FirstVault).RemoteVaultID)
	return &Pair{Server: server, Clock: clock, A: a, B: b}
}

func (p *Pair) GetVault(t *testing.T) transfer.Vault {
	t.Helper()
	return p.A.GetVault(t, FirstVault)
}
