package providerwire

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/api"
)

func TestCloudCatalogKeepsACompleteListDuringAnOutage(t *testing.T) {
	t.Parallel()
	catalog := NewCloudVaults(func() bool { return false })
	offline := server.NewAPIError(server.CodeUnavailable, "error.unreachable")
	books := []api.RemoteVault{{RemoteID: "books", Name: "Books"}}
	if _, err := catalog.finish(catalog.begin(), books, nil); err != nil {
		t.Fatal(err)
	}
	got, err := catalog.finish(catalog.begin(), nil, offline)
	if err != nil || len(got) != 1 || got[0].Name != "Books" {
		t.Fatalf("the offline catalog is %v, %v", got, err)
	}
	if _, err := catalog.finish(catalog.begin(), []api.RemoteVault{}, nil); err != nil {
		t.Fatal(err)
	}
	got, err = catalog.finish(catalog.begin(), nil, offline)
	if err != nil || len(got) != 0 {
		t.Errorf("the catalog after an empty reply is %v, %v", got, err)
	}
}

func TestCloudCatalogDropsLateRepliesAndRefusedLists(t *testing.T) {
	t.Parallel()
	catalog := NewCloudVaults(func() bool { return false })
	books := []api.RemoteVault{{RemoteID: "books", Name: "Books"}}
	offline := server.NewAPIError(server.CodeUnavailable, "error.unreachable")
	refused := server.NewAPIError(server.CodeFailedPrecondition, "error.accountDeleted")
	if _, err := catalog.finish(catalog.begin(), books, nil); err != nil {
		t.Fatal(err)
	}
	old := catalog.begin()
	catalog.DropAccount()
	if got, err := catalog.finish(old, books, nil); got != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("the old reply returned %v, %v", got, err)
	}
	if got, err := catalog.finish(catalog.begin(), nil, offline); got != nil || !errors.Is(err, offline) {
		t.Errorf("the new account read %v, %v", got, err)
	}
	if _, err := catalog.finish(catalog.begin(), books, nil); err != nil {
		t.Fatal(err)
	}
	if got, err := catalog.finish(catalog.begin(), nil, refused); got != nil || !errors.Is(err, refused) {
		t.Errorf("the refusal returned %v, %v", got, err)
	}
	if got, err := catalog.finish(catalog.begin(), nil, offline); got != nil || !errors.Is(err, offline) {
		t.Errorf("the revoked account read %v, %v", got, err)
	}
}

func TestCloudCatalogDropsTheReplyOfAStoppedServer(t *testing.T) {
	t.Parallel()
	closed := false
	catalog := NewCloudVaults(func() bool { return closed })
	pending := catalog.begin()
	closed = true
	if got, err := catalog.finish(pending, []api.RemoteVault{{RemoteID: "books", Name: "Books"}}, nil); got != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("the stopped server returned %v, %v", got, err)
	}
}
