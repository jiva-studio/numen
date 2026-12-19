package syncvault_test

import (
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/restoretest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/unsaved"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
)

func newDiskPair(t *testing.T) *pair {
	t.Helper()
	clock := synctest.NewClock(synctest.GetStart())
	server := synctest.NewServer(t, clock)
	words := synctest.NewWords(t)
	a := synctest.NewFirstComputer(t, server, clock, string(source), words)
	a.Connect(t, source)
	b := synctest.NewComputer(t, server, clock, hosttest.CreateOnDisk(t, string(target), nil))
	b.Fake.StartRestore(words)
	if _, err := restoretest.Complete(t.Context(), b.Client, b.SignAsRecoveryForAccount, b.Server.AccountURL, b.Server.NewHTTP(), b.Clock.Now); err != nil {
		t.Fatal(err)
	}
	if err := b.SignIn(t.Context()); err != nil {
		t.Fatal(err)
	}
	b.ConnectExisting(t, target, a.Link(t, source).RemoteVaultID)
	return &pair{server: server, a: a, b: b}
}

func TestSyncVault_ANoteWhereTheVaultHasAFolderIsSkippedAndTheRestOfThePullIsApplied(t *testing.T) {
	p := newDiskPair(t)
	p.a.WriteNote(source, "Plain.md", "plain")
	sync(t, p.a, source)
	p.a.WriteNote(source, "Taken.md", "taken")
	sync(t, p.a, source)
	p.a.WriteNote(source, "After.md", "after")
	sync(t, p.a, source)
	vaultPath := p.b.Vaults.With(target).Vault().Path
	if err := os.Mkdir(filepath.Join(vaultPath, "Taken.md"), 0o755); err != nil {
		t.Fatal(err)
	}

	sync(t, p.b, target)
	first := p.b.Link(t, target).ServerSeq
	wantNote(t, p.b, target, "After.md", "after")
	sync(t, p.b, target)

	wantNote(t, p.b, target, "Plain.md", "plain")
	if info, err := os.Stat(filepath.Join(vaultPath, "Taken.md")); err != nil || !info.IsDir() {
		t.Errorf("Taken.md = %v, %v, want the folder left as it was", info, err)
	}
	if first == 0 {
		t.Error("the position on the server stayed at 0, want it moved past the applied note")
	}
	item, isRaised := findUnsavedItem(p.b)
	if !isRaised || item.Text != unsaved.GetText(1) || !strings.Contains(item.Detail, "Taken.md") {
		t.Errorf("health item = %+v (raised: %v), want %q naming Taken.md", item, isRaised, unsaved.GetText(1))
	}
}

func TestSyncVault_ANoteBelowAFileOfTheVaultIsSkippedAndTheRestOfThePullIsApplied(t *testing.T) {
	p := newDiskPair(t)
	p.a.WriteNote(source, "Plain.md", "plain")
	sync(t, p.a, source)
	p.a.WriteNote(source, "Taken/Inner.md", "inner")
	sync(t, p.a, source)
	p.a.WriteNote(source, "After.md", "after")
	sync(t, p.a, source)
	vaultPath := p.b.Vaults.With(target).Vault().Path
	if err := os.WriteFile(filepath.Join(vaultPath, "Taken"), []byte("a file"), 0o600); err != nil {
		t.Fatal(err)
	}

	sync(t, p.b, target)
	first := p.b.Link(t, target).ServerSeq
	wantNote(t, p.b, target, "After.md", "after")
	sync(t, p.b, target)

	wantNote(t, p.b, target, "Plain.md", "plain")
	if text, err := os.ReadFile(filepath.Join(vaultPath, "Taken")); err != nil || string(text) != "a file" {
		t.Errorf("Taken = %q, %v, want the file left as it was", text, err)
	}
	if first == 0 {
		t.Error("the position on the server stayed at 0, want it moved past the applied note")
	}
	item, isRaised := findUnsavedItem(p.b)
	if !isRaised || item.Text != unsaved.GetText(1) || !strings.Contains(item.Detail, "Taken/Inner.md") {
		t.Errorf("health item = %+v (raised: %v), want %q naming Taken/Inner.md", item, isRaised, unsaved.GetText(1))
	}
}
