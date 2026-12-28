package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health/healthtest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/searchsource"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/model"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/console"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/profilefiles"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/sourcehealth"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/ports"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/usecase/search"
)

type grantedTurn struct{}

func (grantedTurn) Release() error { return nil }

func (grantedTurn) WatchWaiting() <-chan struct{} { return nil }

func grantTurn(context.Context, host.Work) (host.Turn, error) { return grantedTurn{}, nil }

func noPlaces(string) (host.PlaceSearch, error) { return nil, errors.New("no host") }

func noHealth() (*health.Client, error) { return nil, hostcall.ErrNoHost }

func newReporter(host *healthtest.Host) *sourcehealth.Reporter {
	return sourcehealth.New(func() (*health.Client, error) {
		endpoint, err := hostcall.ReadVars(host.BuildVars(linkedToken))
		if err != nil {
			return nil, err
		}
		return health.NewClient(endpoint), nil
	}, console.Report)
}

func TestADescriptionRefusedAsRateLimitedNamesTheConnection(t *testing.T) {
	hostHealth := healthtest.NewHost(t)
	busy := connection.Failure{ConnectionName: "Atlas", Code: connection.ReasonRateLimited}

	observeLimit(t.Context(), newReporter(hostHealth), ports.LimitReachedError{Err: &connection.AllFailedError{Failures: []connection.Failure{busy}}})

	items := hostHealth.List()
	if len(items) != 1 || items[0].Text != "health.connectionsFailed.rateLimited" || items[0].Params["connections"] != "Atlas" {
		t.Errorf("health items = %+v, want one that says Atlas is rate limited", items)
	}
}

func TestAModelThatHasNoProfileIsAFailedPrecondition(t *testing.T) {
	t.Setenv("NUMEN_EMBEDDING_MODEL", "owner/model")
	hostHealth := healthtest.NewHost(t)
	h := newHandler(newServer(profilefiles.Directory{}, nil, nil, grantTurn), noPlaces, newReporter(hostHealth))

	_, describeErr := h.Describe(t.Context())
	if !hasCode(describeErr, "failed_precondition") {
		t.Fatalf("Describe error %v, want FailedPrecondition", describeErr)
	}

	_, indexErr := h.IndexTexts(t.Context(), searchsource.Place{}, []searchsource.Text{{ChunkID: "1", Text: "text"}})
	_, searchErr := h.SearchChunks(t.Context(), searchsource.Place{VaultID: "V", Recipe: "r"}, searchsource.Query{Text: "q"})

	if !hasCode(indexErr, "failed_precondition") || !hasCode(searchErr, "failed_precondition") {
		t.Fatalf("IndexTexts error %v and SearchChunks error %v, want FailedPrecondition", indexErr, searchErr)
	}
	if items := hostHealth.List(); len(items) != 1 || items[0].Key != "source" {
		t.Fatalf("health items after embed failure = %+v, want one source item", items)
	}
}

func hasCode(err error, code string) bool {
	return err != nil && strings.HasPrefix(err.Error(), code+": ")
}

func TestSearchChunksMapsUnavailablePlaceToUnavailable(t *testing.T) {
	noHostErr := errors.New("no host")
	h := handler{
		search: search.NewChunks(
			func(_ context.Context, _ model.Role, _ []string) ([][]float32, error) {
				return [][]float32{{1, 2, 3}}, nil
			},
			func(string) (host.PlaceSearch, error) { return nil, noHostErr },
		),
	}

	_, err := h.SearchChunks(t.Context(), searchsource.Place{VaultID: "V", Recipe: "r"}, searchsource.Query{Text: "q"})

	if !hasCode(err, "unavailable") || !errors.Is(err, noHostErr) {
		t.Fatalf("SearchChunks error = %v, want Unavailable wrapping %v", err, noHostErr)
	}
}

func TestAFailedConnectionIsReportedWithItsReason(t *testing.T) {
	refused := connection.Failure{ConnectionName: "Atlas", Code: connection.ReasonRejectedKey}
	alsoRefused := connection.Failure{ConnectionName: "Globe", Code: connection.ReasonRejectedKey}
	unpaid := connection.Failure{ConnectionName: "Globe", Code: connection.ReasonPaymentRequired}
	for name, one := range map[string]struct {
		err         error
		text        string
		connections string
	}{
		"one reason": {
			&connection.AllFailedError{Failures: []connection.Failure{refused, alsoRefused}}, "health.connectionsFailed.rejectedKey", "Atlas, Globe",
		},
		"several reasons": {
			&connection.AllFailedError{Failures: []connection.Failure{refused, unpaid, refused}}, "health.connectionsFailed", "Atlas, Globe, Atlas",
		},
		"a stopped request": {
			&connection.StoppedError{ConnectionName: "Atlas", Code: connection.ReasonInvalidRequest}, "health.connectionsFailed.invalidRequest", "Atlas",
		},
		"another failure": {errors.New("open model.onnx: no such file"), "health.modelUnavailable", ""},
	} {
		if text, params := getHealthText(one.err); text != one.text || params["connections"] != one.connections {
			t.Errorf("%s: the text is %s of %v, want %s of %q", name, text, params, one.text, one.connections)
		}
	}
}
