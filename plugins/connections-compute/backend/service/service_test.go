package service

import (
	"context"
	"crypto/ed25519"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account/accounttest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/searchsource"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/signintest"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/embedding"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/fakecompute"
	accountadapter "github.com/jiva-studio/numen/plugins/connections-compute/backend/internal/adapter/account"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/internal/adapter/clock"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/usecase/hostsettings"
)

// index is the index of the core for one vault: it keeps the query vector of each search and answers the chunks
// it holds.
type index struct {
	mu      sync.Mutex
	queries []host.NearestQuery
	vaults  []string
}

func (i *index) open(vaultID string) (host.PlaceSearch, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.vaults = append(i.vaults, vaultID)
	return i, nil
}

func (i *index) FindNearestChunks(_ context.Context, query host.NearestQuery) ([]host.NearestMatch, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.queries = append(i.queries, query)
	return []host.NearestMatch{{ChunkID: "41", Similarity: 0.9}, {ChunkID: "7", Similarity: 0.84}}, nil
}

// pluginID is the id of this plugin, which the host signs the challenge of the sign-in server under.
const pluginID = "md.numen.connections.compute"

type world struct {
	source sourceHandler
	stand  *fakecompute.Server
	signIn *signintest.Server
	index  *index
}

func isSignedForCompute(deviceSignKey, message, signature []byte) bool {
	return len(signature) == ed25519.SignatureSize && identity.VerifyForPlugin(deviceSignKey, pluginID, message, [ed25519.SignatureSize]byte(signature))
}

func newWorld(t *testing.T, tokens ...string) world {
	t.Helper()
	identityHost := accounttest.NewFake(t, pluginID)
	endpoint, err := hostcall.ReadVars(identityHost.BuildVars("plugin-token"))
	if err != nil {
		t.Fatal(err)
	}
	signIn := signintest.NewServer(t, clock.System{}.Now, isSignedForCompute, tokens...)
	stand := fakecompute.NewServer(t, tokens[0])
	stand.SetModel(embedding.GetComputeModel().Name, embedding.GetComputeModel().Dimensions)
	settings := &hostsettings.Store{}
	settings.Apply(map[string]string{hostsettings.SettingServer: stand.URL, hostsettings.SettingSignInServer: signIn.URL})
	places := &index{}
	source := build(machine{
		identity: accountadapter.New(account.NewClient(endpoint)), clock: clock.System{}, places: places.open,
	}, settings, http.DefaultClient)
	return world{source: source, stand: stand, signIn: signIn, index: places}
}

func TestTheSourceDescribesTheVectorsOfTheComputeModel(t *testing.T) {
	described, err := newWorld(t, "session-1").source.Describe(t.Context())

	if err != nil || described.Recipe != embedding.GetComputeModel().GetRecipe() || described.Width != 1024 || described.Concurrency != 1 || described.FloorHint <= 0 {
		t.Errorf("description = %+v, %v", described, err)
	}
}

func TestTheSourceIndexesThroughComputeAndSendsOnlyTheTextOfTheChunks(t *testing.T) {
	w := newWorld(t, "session-1")
	texts := []searchsource.Text{
		{ChunkID: "41", Path: "Journal/Tides of March.md", Text: "The spring tide came early"},
		{ChunkID: "7", Path: "Library/Moon.pdf", VersionID: "v3-moon", Text: "The moon pulls the sea"},
	}

	vectors, err := w.source.IndexTexts(t.Context(), searchsource.Place{VaultID: "vault-1", Recipe: embedding.GetComputeModel().GetRecipe()}, texts)

	if err != nil || len(vectors) != 2 || len(vectors[0]) != embedding.GetComputeModel().Dimensions {
		t.Fatalf("got %d vectors, %v", len(vectors), err)
	}
	sent := w.stand.ListEmbedRequests()
	if len(sent) != 1 || !slices.Equal(sent[0].Input, []string{"passage: The spring tide came early", "passage: The moon pulls the sea"}) {
		t.Fatalf("the server got %v, want the two texts in order", sent)
	}
	for _, private := range []string{"Journal", "Tides of March", "Moon.pdf", "v3-moon", "vault-1"} {
		if strings.Contains(string(sent[0].Body), private) {
			t.Errorf("the request carries %q", private)
		}
	}
}

func TestTheSourceSearchesTheIndexWithTheVectorOfTheQueryFromCompute(t *testing.T) {
	w := newWorld(t, "session-1")
	place := searchsource.Place{VaultID: "vault-1", Recipe: embedding.GetComputeModel().GetRecipe()}

	matches, err := w.source.SearchChunks(t.Context(), place, searchsource.Query{Text: "when is the tide high", Limit: 5, Floor: 0.8})
	if err != nil {
		t.Fatal(err)
	}
	want, err := w.source.EmbedQueries(t.Context(), []string{"when is the tide high"})
	if err != nil {
		t.Fatal(err)
	}

	if len(matches) != 2 || matches[0].ChunkID != "41" || matches[1].ChunkID != "7" {
		t.Errorf("matches = %+v, want the chunks of the index in its order", matches)
	}
	query := w.index.queries[0]
	if !slices.Equal(query.Vector, want[0]) || query.Recipe != place.Recipe || query.Limit != 5 || query.Floor != 0.8 || w.index.vaults[0] != "vault-1" {
		t.Errorf("the index got %+v in %v, want the vector of the query in the place", query, w.index.vaults)
	}
	if sent := w.stand.ListEmbedRequests(); !slices.Equal(sent[0].Input, []string{"query: when is the tide high"}) {
		t.Errorf("the server got %v, want the query with its prefix", sent[0].Input)
	}
}

func TestThePluginSignsInAgainWhenTheServerEndedTheSession(t *testing.T) {
	w := newWorld(t, "session-1", "session-2")
	texts := []searchsource.Text{{ChunkID: "1", Text: "Low tide at noon"}}
	if _, err := w.source.IndexTexts(t.Context(), searchsource.Place{}, texts); err != nil {
		t.Fatal(err)
	}

	w.stand.SetToken("session-2")
	_, err := w.source.IndexTexts(t.Context(), searchsource.Place{}, texts)

	if err != nil || w.signIn.CountSignIns() != 2 {
		t.Errorf("err = %v after %d sign-ins, want an answer after a second sign-in", err, w.signIn.CountSignIns())
	}
}

func TestALimitOfTheServerPausesTheIndexUntilTheResetAndMakesSearchUnavailable(t *testing.T) {
	w := newWorld(t, "session-1")
	w.stand.SetTokenLimit(0)

	_, indexErr := w.source.IndexTexts(t.Context(), searchsource.Place{}, []searchsource.Text{{ChunkID: "1", Text: "Low tide at noon"}})
	_, queryErr := w.source.EmbedQueries(t.Context(), []string{"tide"})

	pause, isPause := errors.AsType[*searchsource.PauseError](indexErr)
	if !isPause || !pause.Until.Equal(time.Unix(fakecompute.LimitEnd, 0)) {
		t.Errorf("indexing gave %v, want a pause until the reset of the limit", indexErr)
	}
	if queryErr == nil || !strings.Contains(queryErr.Error(), "unavailable") {
		t.Errorf("a query gave %v, want unavailable", queryErr)
	}
}
