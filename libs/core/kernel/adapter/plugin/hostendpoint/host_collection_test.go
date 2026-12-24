package hostendpoint

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

type recordedCollection struct {
	owner  string
	vault  domain.VaultID
	source plugin.CollectionSource
}

type collectionManifests struct {
	Manifests
	owner string
}

func (c collectionManifests) HasCapability(id, capability string) bool {
	return id == c.owner && capability == "search.collection"
}

func (r *recordedCollection) SetCollectionEnabled(context.Context, domain.VaultID, string, string, bool) (int64, error) {
	return 7, nil
}

func (r *recordedCollection) PublishCollectionSource(_ context.Context, id domain.VaultID, owner string, source plugin.CollectionSource) error {
	r.owner, r.vault, r.source = owner, id, source
	return nil
}

func TestCollectionPublicationRequiresTheOwnerAndAnExplicitVault(t *testing.T) {
	const owner = "org.example.history"
	callers := newSearchCallers(&recordingSearch{})
	callers.plugins["history"] = owner
	recorded := &recordedCollection{}
	callers.search.Collections = recorded
	var wakes []domain.VaultID
	callers.search.WakeCollections = func(id domain.VaultID) { wakes = append(wakes, id) }
	endpoint := &collectionEndpoint{searchEndpoint{endpoint: &Endpoint{callers: callers.asCallers()}}}
	endpoint.endpoint.callers.Manifests = collectionManifests{owner: owner}
	req := connect.NewRequest(&v1.PublishCollectionSourceRequest{
		Collection: "chats", Generation: 7, Revision: 9, SourceId: "chat", Kind: "chat",
		Passages: []*v1.PublishedPassage{{Selector: "message", GroupId: "run", Ordinal: 2, Text: "Wolves"}},
	})
	req.Header().Set("Authorization", "Bearer history")
	if _, err := endpoint.PublishCollectionSource(t.Context(), req); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("missing vault: %v", err)
	}
	req.Header().Set(vault.Header, "v1")
	req.Header().Set("Authorization", "Bearer token-a")
	if _, err := endpoint.PublishCollectionSource(t.Context(), req); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("foreign owner: %v", err)
	}
	if recorded.owner != "" || len(wakes) != 0 {
		t.Fatal("an unauthorized write reached the index")
	}
	req.Header().Set("Authorization", "Bearer history")
	if _, err := endpoint.PublishCollectionSource(t.Context(), req); err != nil {
		t.Fatal(err)
	}
	if len(wakes) != 1 || wakes[0] != "v1" {
		t.Fatalf("vector passes: %v", wakes)
	}
	if recorded.owner != owner || recorded.vault != "v1" || recorded.source.Generation != 7 ||
		len(recorded.source.Passages) != 1 || recorded.source.Passages[0].GroupID != "run" ||
		recorded.source.Passages[0].Ordinal != 2 || recorded.source.Kind != "chat" {
		t.Fatalf("published: %+v", recorded)
	}
}
