package service

import (
	"context"
	"crypto/ed25519"
	"encoding/binary"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account/accounttest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/speech"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/speech/speechtest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/searchsource"
	"github.com/jiva-studio/numen/libs/shared/computeprotocol"
	"github.com/jiva-studio/numen/libs/shared/computeprotocol/computetest"
	computev1 "github.com/jiva-studio/numen/libs/shared/computeprotocol/gen/numen/compute/v1"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/signintest"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/embedding"
	accountadapter "github.com/jiva-studio/numen/plugins/connections-compute/backend/internal/adapter/account"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/internal/adapter/clock"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/internal/adapter/requestid"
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

type world struct {
	source   sourceHandler
	provider connection.Provider
	stand    *computetest.Server
	signIn   *signintest.Server
	index    *index
}

// isSignedForCompute reports whether the device signed the message under the plugin id of Compute, the one the
// server opens a session of Compute for.
func isSignedForCompute(deviceSignKey, message, signature []byte) bool {
	return len(signature) == ed25519.SignatureSize && identity.VerifyForPlugin(deviceSignKey, computeprotocol.SignInPluginID, message, [ed25519.SignatureSize]byte(signature))
}

func newWorld(t *testing.T, tokens ...string) world {
	t.Helper()
	identityHost := accounttest.NewFake(t, computeprotocol.SignInPluginID)
	endpoint, err := hostcall.ReadVars(identityHost.BuildVars("plugin-token"))
	if err != nil {
		t.Fatal(err)
	}
	signIn := signintest.NewServer(t, isSignedForCompute, tokens...)
	stand := computetest.NewServer(t, tokens[0])
	stand.SetModel(embedding.GetComputeModel().Name, embedding.GetComputeModel().Dimensions)
	settings := &addresses{}
	settings.update(map[string]string{settingServer: stand.URL, settingSignInServer: signIn.URL})
	places := &index{}
	source, provider := build(machine{
		identity: accountadapter.New(account.NewClient(endpoint)), clock: clock.System{}, ids: requestid.Random{}, places: places.open,
	}, settings, http.DefaultClient)
	return world{source: source, provider: provider, stand: stand, signIn: signIn, index: places}
}

func TestTheSourceDescribesTheVectorsOfTheComputeModel(t *testing.T) {
	described, err := newWorld(t, "session-1").source.Describe(t.Context())

	if err != nil || described.Recipe != embedding.GetComputeModel().GetRecipe() || described.Width != 1024 || described.Concurrency != 1 || described.FloorHint <= 0 {
		t.Errorf("description = %+v, %v", described, err)
	}
}

func TestTheSourceIndexesThroughComputeAndOnlyTheTextOfTheChunksLeavesTheDevice(t *testing.T) {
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
	if len(sent) != 1 || !slices.Equal(sent[0].GetTexts(), []string{"passage: The spring tide came early", "passage: The moon pulls the sea"}) {
		t.Fatalf("the server got %v, want the two texts in order", sent)
	}
	for _, private := range []string{"Journal", "Tides of March", "Moon.pdf", "v3-moon", "vault-1"} {
		if strings.Contains(sent[0].String(), private) {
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
	if sent := w.stand.ListEmbedRequests(); !slices.Equal(sent[0].GetTexts(), []string{"query: when is the tide high"}) {
		t.Errorf("the server got %v, want the query with its prefix", sent[0].GetTexts())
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

func TestALimitOfTheServerLeavesTheIndexUnavailable(t *testing.T) {
	w := newWorld(t, "session-1")
	w.stand.SetLimit(computev1.Metric_METRIC_EMBED_TOKENS, 0)

	_, err := w.source.IndexTexts(t.Context(), searchsource.Place{}, []searchsource.Text{{ChunkID: "1", Text: "Low tide at noon"}})

	if err == nil || !strings.Contains(err.Error(), "unavailable") {
		t.Errorf("err = %v, want unavailable", err)
	}
}

// buildWAV returns a mono 16-bit WAV file of 16 kHz of silence that lasts the seconds.
func buildWAV(seconds int) []byte {
	const byteRate = 32000
	wav := []byte("RIFF\x00\x00\x00\x00WAVEfmt ")
	wav = binary.LittleEndian.AppendUint32(wav, 16)
	wav = binary.LittleEndian.AppendUint16(wav, 1)
	wav = binary.LittleEndian.AppendUint16(wav, 1)
	wav = binary.LittleEndian.AppendUint32(wav, 16000)
	wav = binary.LittleEndian.AppendUint32(wav, byteRate)
	wav = binary.LittleEndian.AppendUint16(wav, 2)
	wav = binary.LittleEndian.AppendUint16(wav, 16)
	wav = append(wav, "data"...)
	wav = binary.LittleEndian.AppendUint32(wav, checkedint.ClampUint32(seconds*byteRate))
	return append(wav, make([]byte, seconds*byteRate)...)
}

func TestSpeechTranscribeReturnsTheSegmentsOfCompute(t *testing.T) {
	w := newWorld(t, "session-1")
	w.stand.SetTranscript(
		&computev1.Segment{StartMs: 0, EndMs: 900, Text: "Buy lemons"},
		&computev1.Segment{StartMs: 900, EndMs: 2000, Text: "and call grandma"},
	)

	result, err := speechtest.Transcribe(t.Context(), w.provider, connection.Call{Type: "numen-compute"},
		&speech.TranscribeRequest{Source: buildWAV(2), Language: "auto", MaxMs: 60_000})

	if err != nil {
		t.Fatal(err)
	}
	segments := result.GetSegments()
	if len(segments) != 2 || segments[1].GetStartMs() != 900 || segments[1].GetEndMs() != 2000 || segments[1].GetText() != "and call grandma" || result.GetUsedMs() != 2000 {
		t.Errorf("result = %v, want the two segments of the server and 2000 ms used", result)
	}
}

func TestSpeechTranscribeOverTheLimitOfTheServerTriesTheNextConnectionAfterTheLimit(t *testing.T) {
	w := newWorld(t, "session-1")
	w.stand.SetTranscript(&computev1.Segment{EndMs: 2000, Text: "Buy lemons"})
	w.stand.SetLimit(computev1.Metric_METRIC_SPEECH_SECONDS, 0)

	_, err := speechtest.Transcribe(t.Context(), w.provider, connection.Call{Type: "numen-compute"}, &speech.TranscribeRequest{Source: buildWAV(2)})

	retryAfter, isTryNext := connection.IsTryNext(err)
	if want := max(time.Until(time.Unix(computetest.PeriodEnd, 0)), 0); !isTryNext || retryAfter < want-time.Minute {
		t.Errorf("err = %v with a wait of %s, want a try-next until the end of the period", err, retryAfter)
	}
}

func TestSpeechTranscribeRefusesARecordingLongerThanTheCallAllows(t *testing.T) {
	w := newWorld(t, "session-1")

	_, err := speechtest.Transcribe(t.Context(), w.provider, connection.Call{Type: "numen-compute"}, &speech.TranscribeRequest{Source: buildWAV(3), MaxMs: 2000})

	if !connection.IsStop(err) || w.signIn.CountSignIns() != 0 {
		t.Errorf("err = %v after %d sign-ins, want a stop before any call", err, w.signIn.CountSignIns())
	}
}

func TestTheConnectionOfComputeIsDetected(t *testing.T) {
	found, err := detectConnections(t.Context(), connection.Call{Type: "numen-compute"})

	if err != nil || len(found) != 1 || found[0].Name != "Numen Compute" {
		t.Errorf("detected %+v, %v", found, err)
	}
}
