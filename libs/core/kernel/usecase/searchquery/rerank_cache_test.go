package searchquery

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/connection"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/modelcall"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/operationresult"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
)

type rerankCache struct {
	results           map[string][]byte
	readErr, writeErr error
}

func (s rerankCache) FindResults(context.Context, string, string, []string, time.Time) (map[string][]byte, error) {
	return s.results, s.readErr
}

func (s rerankCache) SaveResults(context.Context, string, string, map[string][]byte, time.Time) error {
	return s.writeErr
}

type rerankResponse struct {
	payload []byte
}

func (s rerankResponse) Call(context.Context, string, modelcall.Request, modelcall.Send) ([]byte, error) {
	return s.payload, nil
}

func TestRerankCacheErrorsAndCompleteHits(t *testing.T) {
	input := rerankInput{query: "tide", texts: []string{"one"}}
	hash := operationresult.GetRerankInputHash(input.query, input.instruction, input.texts[0])
	rr := reranker{
		resolve: func(string) (connection.Resolution, error) { return connection.Resolution{}, nil },
		clock:   testsupport.NewClock(),
		results: rerankCache{results: map[string][]byte{hash: operationresult.EncodeScore(0.5)}},
	}
	result, err := rr.scoreWith(t.Context(), modelcall.Row{}, input)
	if err != nil || len(result.scores) != 1 || result.scores[0] != 0.5 || result.report.ReusedCount != 1 {
		t.Fatalf("cached result = %+v, %v, want score 0.5", result, err)
	}
	failure := errors.New("cache unavailable")
	rr.results = rerankCache{readErr: failure}
	if _, err := rr.scoreWith(t.Context(), modelcall.Row{}, input); !errors.Is(err, failure) {
		t.Errorf("read error = %v, want cache failure", err)
	}
	rr.results = rerankCache{writeErr: failure}
	rr.calls = rerankResponse{payload: []byte{0x0d, 0, 0, 0, 0x3f}}
	if _, err := rr.scoreWith(t.Context(), modelcall.Row{}, input); !errors.Is(err, failure) {
		t.Errorf("write error = %v, want cache failure", err)
	}
}

func TestRerankRejectsMalformedResponse(t *testing.T) {
	rr := reranker{calls: rerankResponse{payload: []byte{0x00}}}
	err := rr.callBatch(t.Context(), modelcall.Row{}, rerankInput{query: "tide", texts: []string{"one"}}, []int{0}, make([]float64, 1))
	if err == nil {
		t.Error("malformed result accepted")
	}
}
