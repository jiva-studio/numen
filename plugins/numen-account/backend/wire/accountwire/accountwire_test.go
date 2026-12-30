package accountwire_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-account/backend/api"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/internal/adapter/datafile"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/usecase/accountdata"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/usecase/identitysetup"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/wire/accountwire"
)

type stubIdentity struct {
	id      session.Identity
	err     error
	signErr error
}

func (s stubIdentity) GetPublicIdentity(context.Context) (session.Identity, error) {
	return s.id, s.err
}

func (s stubIdentity) SignAsDevice(context.Context, []byte) ([]byte, error) {
	return []byte("sig"), s.signErr
}

type stubCore struct{}

func (stubCore) PutAccountDeleted(context.Context, string) error { return nil }

type stubDeletion struct {
	deleted bool
}

func (s *stubDeletion) IsDeleted() bool { return s.deleted }
func (s *stubDeletion) SetDeleted()     { s.deleted = true }

type stubChallenges struct {
	err error
}

func (s stubChallenges) GetAccountDeleteChallenge(context.Context, []byte) (session.Challenge, error) {
	if s.err != nil {
		return session.Challenge{}, s.err
	}
	return session.Challenge{ID: []byte("ch-1"), Message: []byte("msg")}, nil
}

func (s stubChallenges) GetVaultDeleteChallenge(context.Context, []byte, []byte) (session.Challenge, error) {
	return session.Challenge{}, nil
}

type stubAccountData struct {
	deleteErr error
	exportDoc []byte
	exportErr error
}

func (s stubAccountData) DeleteAccount(context.Context, []byte, []byte) error {
	return s.deleteErr
}

func (s stubAccountData) ExportAccount(context.Context) ([]byte, error) {
	return s.exportDoc, s.exportErr
}

func TestAccount_ReturnsErrorBeforeUse(t *testing.T) {
	acc := accountwire.New(nil)
	if _, err := acc.GetAccountState(t.Context(), api.GetAccountStateRequest{}); err == nil {
		t.Error("GetAccountState before Use: expected error, got nil")
	}
	if _, err := acc.DeleteCloudData(t.Context(), api.DeleteCloudDataRequest{}); err == nil {
		t.Error("DeleteCloudData before Use: expected error, got nil")
	}
	if _, err := acc.ExportAccountData(t.Context(), api.ExportAccountDataRequest{}); err == nil {
		t.Error("ExportAccountData before Use: expected error, got nil")
	}
}

func TestAccount_GetAccountState(t *testing.T) {
	t.Run("no identity returns empty state without error", func(t *testing.T) {
		acc := accountwire.New(nil)
		deps := accountdata.Deps{Identity: stubIdentity{err: session.ErrNoIdentity}, Deletion: &stubDeletion{}}
		acc.Use(accountdata.NewReadState(deps), accountdata.NewDeleteCloudData(deps), accountdata.NewExportAccount(deps))

		resp, err := acc.GetAccountState(t.Context(), api.GetAccountStateRequest{})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if resp.HasIdentity || resp.Account != "" || resp.IsDeleted {
			t.Fatalf("resp = %+v, want empty", resp)
		}
	})

	t.Run("unexpected error is returned", func(t *testing.T) {
		boom := errors.New("boom")
		acc := accountwire.New(nil)
		deps := accountdata.Deps{Identity: stubIdentity{err: boom}, Deletion: &stubDeletion{}}
		acc.Use(accountdata.NewReadState(deps), accountdata.NewDeleteCloudData(deps), accountdata.NewExportAccount(deps))

		if _, err := acc.GetAccountState(t.Context(), api.GetAccountStateRequest{}); !errors.Is(err, boom) {
			t.Fatalf("err = %v, want boom", err)
		}
	})

	t.Run("returns account fingerprint and deletion state", func(t *testing.T) {
		acc := accountwire.New(nil)
		deps := accountdata.Deps{
			Identity: stubIdentity{id: session.Identity{AccountFingerprint: "acct-fp"}},
			Deletion: &stubDeletion{deleted: true},
		}
		acc.Use(accountdata.NewReadState(deps), accountdata.NewDeleteCloudData(deps), accountdata.NewExportAccount(deps))

		resp, err := acc.GetAccountState(t.Context(), api.GetAccountStateRequest{})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !resp.HasIdentity || resp.Account != "acct-fp" || !resp.IsDeleted {
			t.Fatalf("resp = %+v, want HasIdentity=true Account=acct-fp IsDeleted=true", resp)
		}
	})
}

func TestAccount_DeleteCloudDataAndExportAccountData(t *testing.T) {
	boom := errors.New("boom")

	t.Run("delete succeeds and returns error on failure", func(t *testing.T) {
		deletion, dir := &stubDeletion{}, t.TempDir()
		acc := accountwire.New(nil)
		deps := accountdata.Deps{
			Core:       stubCore{},
			Identity:   stubIdentity{id: session.Identity{AccountFingerprint: "acct-fp", DeviceSignKey: []byte("k")}},
			Challenges: stubChallenges{},
			Account:    stubAccountData{exportDoc: []byte(`{"ok":true}`)},
			Deletion:   deletion,
			Marks:      datafile.New(func() (string, error) { return dir, nil }).GetDeletions("https://account.example"),
		}
		acc.Use(accountdata.NewReadState(deps), accountdata.NewDeleteCloudData(deps), accountdata.NewExportAccount(deps))

		if _, err := acc.DeleteCloudData(t.Context(), api.DeleteCloudDataRequest{}); err != nil {
			t.Fatalf("DeleteCloudData error: %v", err)
		}
		if !deletion.deleted {
			t.Error("expected deletion state to be set")
		}

		exported, err := acc.ExportAccountData(t.Context(), api.ExportAccountDataRequest{})
		if err != nil {
			t.Fatalf("ExportAccountData error: %v", err)
		}
		if exported.Document != `{"ok":true}` {
			t.Errorf("Document = %q, want {\"ok\":true}", exported.Document)
		}
	})

	t.Run("delete and export propagate errors", func(t *testing.T) {
		acc, dir := accountwire.New(nil), t.TempDir()
		deps := accountdata.Deps{
			Identity:   stubIdentity{id: session.Identity{AccountFingerprint: "acct-fp"}},
			Challenges: stubChallenges{},
			Account:    stubAccountData{deleteErr: boom, exportErr: boom},
			Deletion:   &stubDeletion{},
			Marks:      datafile.New(func() (string, error) { return dir, nil }).GetDeletions("https://account.example"),
		}
		acc.Use(accountdata.NewReadState(deps), accountdata.NewDeleteCloudData(deps), accountdata.NewExportAccount(deps))

		if _, err := acc.DeleteCloudData(t.Context(), api.DeleteCloudDataRequest{}); !errors.Is(err, boom) {
			t.Fatalf("DeleteCloudData err = %v, want boom", err)
		}
		if _, err := acc.ExportAccountData(t.Context(), api.ExportAccountDataRequest{}); !errors.Is(err, boom) {
			t.Fatalf("ExportAccountData err = %v, want boom", err)
		}
	})
}

type countedCreator struct {
	stubIdentity
	creations int
}

func (c *countedCreator) GetOrCreateIdentity(context.Context) (session.Identity, error) {
	c.creations++
	return session.Identity{AccountFingerprint: "acct", IsBackedUp: false}, nil
}

func TestGetOrCreateIdentity_CreatesNothingForARequestThatIsReadOnly(t *testing.T) {
	creator := &countedCreator{stubIdentity: stubIdentity{err: session.ErrNoIdentity}}
	acc := accountwire.New(identitysetup.NewGetOrCreate(creator))

	read, err := acc.GetOrCreateIdentity(t.Context(), api.GetOrCreateIdentityRequest{IsReadOnly: true})
	if err != nil || read.IsBackedUp || creator.creations != 0 {
		t.Fatalf("read only = %+v, %v after %d creations, want no backup and no creation", read, err, creator.creations)
	}
	if _, err := acc.GetOrCreateIdentity(t.Context(), api.GetOrCreateIdentityRequest{IsReadOnly: false}); err != nil || creator.creations != 1 {
		t.Errorf("error = %v after %d creations, want one creation", err, creator.creations)
	}
}

func TestGetOrCreateIdentity_FailsOnAWindowWithoutIdentitySetup(t *testing.T) {
	if _, err := accountwire.New(nil).GetOrCreateIdentity(t.Context(), api.GetOrCreateIdentityRequest{}); err == nil {
		t.Error("GetOrCreateIdentity without identity setup: expected error, got nil")
	}
}

// backedUpCreator is the host of a device whose identity is backed up, or whose key store rejects.
type backedUpCreator struct{ err error }

func (c backedUpCreator) GetPublicIdentity(context.Context) (session.Identity, error) {
	return session.Identity{AccountFingerprint: "acct", IsBackedUp: true}, c.err
}

func (c backedUpCreator) GetOrCreateIdentity(context.Context) (session.Identity, error) {
	return session.Identity{AccountFingerprint: "acct", IsBackedUp: true}, c.err
}

func TestGetOrCreateIdentity_ReportsTheBackupAndTheKeyStoreError(t *testing.T) {
	for _, isReadOnly := range []bool{false, true} {
		request := api.GetOrCreateIdentityRequest{IsReadOnly: isReadOnly}
		read, err := accountwire.New(identitysetup.NewGetOrCreate(backedUpCreator{})).GetOrCreateIdentity(t.Context(), request)
		if err != nil || !read.IsBackedUp {
			t.Errorf("read only %v: %+v, %v; want the backup made", isReadOnly, read, err)
		}
		rejecting := accountwire.New(identitysetup.NewGetOrCreate(backedUpCreator{err: session.ErrKeyStore}))
		if _, err := rejecting.GetOrCreateIdentity(t.Context(), request); !errors.Is(err, session.ErrKeyStore) {
			t.Errorf("read only %v: error = %v, want ErrKeyStore", isReadOnly, err)
		}
	}
}
