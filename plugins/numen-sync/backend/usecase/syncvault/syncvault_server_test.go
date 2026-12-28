package syncvault_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
)

const (
	source domain.VaultID = "Test"
	target domain.VaultID = "Copy"
)

type pair struct {
	server *stacktest.Server
	a, b   *synctest.Computer
}

func newPair(t *testing.T) *pair {
	t.Helper()
	clock := stacktest.NewClock(stacktest.GetStart())
	server := stacktest.NewServer(t, clock)
	words := stacktest.NewWords(t)
	a := synctest.NewFirstComputer(t, server, clock, string(source), words)
	a.Connect(t, source)
	b := synctest.NewSecondComputer(t, server, clock, string(target), words, a)
	b.ConnectExisting(t, target, a.Link(t, source).RemoteVaultID)
	return &pair{server: server, a: a, b: b}
}

func sync(t *testing.T, c *synctest.Computer, id domain.VaultID) {
	t.Helper()
	if err := c.Sync(t.Context(), id); err != nil {
		t.Fatalf("pass over %s: %v", id, err)
	}
}

func wantNote(t *testing.T, c *synctest.Computer, id domain.VaultID, path, text string) {
	t.Helper()
	if got, ok := c.ReadNote(id, path); !ok || got != text {
		t.Errorf("note %s of %s = %q (there: %v), want %q", path, id, got, ok, text)
	}
}

func (p *pair) heads(t *testing.T) []*syncv1.StoredRevision {
	t.Helper()
	return p.a.ReadChanges(t, p.a.GetRemoteID(t, source))
}

func (p *pair) getLiveHeads(t *testing.T) []*syncv1.StoredRevision {
	t.Helper()
	return slices.DeleteFunc(p.heads(t), func(one *syncv1.StoredRevision) bool { return one.GetRevision().GetDeleted() })
}

func (p *pair) countCalls(procedure string) int { return p.server.CountCalls(procedure) }

func (p *pair) writeMany(t *testing.T, count int) {
	t.Helper()
	for i := range count {
		p.a.WriteNote(source, fmt.Sprintf("Papers/File %d.pdf", i+1), fmt.Sprintf("file %d", i+1))
	}
}

func wantNoFile(t *testing.T, c *synctest.Computer, id domain.VaultID, path string) {
	t.Helper()
	if got, ok := c.ReadNote(id, path); ok {
		t.Errorf("file %s of %s = %q, want none", path, id, got)
	}
}
