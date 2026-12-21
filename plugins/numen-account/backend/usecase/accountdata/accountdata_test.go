package accountdata_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/usecase/accountdata"
)

const account = "acct-1"

type identity struct{}

func (identity) GetPublicIdentity(context.Context) (session.Identity, error) {
	return session.Identity{AccountFingerprint: account, DeviceSignKey: []byte("device")}, nil
}

func (identity) SignAsDevice(_ context.Context, message []byte) ([]byte, error) {
	return append([]byte("sig:"), message...), nil
}

type challenges struct{}

func (challenges) GetAccountDeleteChallenge(context.Context, []byte) (session.Challenge, error) {
	return session.Challenge{ID: []byte("id"), Message: []byte("delete")}, nil
}

type server struct{ err error }

func (s server) DeleteAccount(context.Context, []byte, []byte) error { return s.err }

func (server) ExportAccount(context.Context) ([]byte, error) {
	return []byte(`{"account":"acct-1"}`), nil
}

type deletion struct{ isDeleted bool }

func (d *deletion) IsDeleted() bool { return d.isDeleted }

func (d *deletion) SetDeleted() { d.isDeleted = true }

func TestDeleteCloudData_RecordsTheDeletionAfterTheServerDeletedTheAccount(t *testing.T) {
	t.Parallel()
	deleted := &deletion{}
	deps := accountdata.Deps{Identity: identity{}, Challenges: challenges{}, Account: server{}, Deletion: deleted}

	if err := accountdata.NewDeleteCloudData(deps).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	state, err := accountdata.NewReadState(deps).Execute(t.Context())
	if err != nil || !state.IsDeleted || state.Account != account {
		t.Errorf("state = %+v, %v; want the account deleted", state, err)
	}
}

func TestDeleteCloudData_RecordsNothingWhenTheServerRefusesTheDeletion(t *testing.T) {
	t.Parallel()
	refused := errors.New("the server is away")
	deleted := &deletion{}
	deps := accountdata.Deps{Identity: identity{}, Challenges: challenges{}, Account: server{err: refused}, Deletion: deleted}

	if err := accountdata.NewDeleteCloudData(deps).Execute(t.Context()); !errors.Is(err, refused) {
		t.Fatalf("Execute = %v, want the refusal", err)
	}

	if deleted.isDeleted {
		t.Error("the deletion was recorded although the server refused it")
	}
}

func TestExportAccount_ReturnsTheDocumentOfTheServer(t *testing.T) {
	t.Parallel()
	deps := accountdata.Deps{Identity: identity{}, Challenges: challenges{}, Account: server{}, Deletion: &deletion{}}

	data, err := accountdata.NewExportAccount(deps).Execute(t.Context())

	if err != nil || string(data) != `{"account":"acct-1"}` {
		t.Errorf("ExportAccount = %q, %v; want the document of the server", data, err)
	}
}
