package searchquery

import (
	"context"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/connection"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/modelcall"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/operationresult"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/port/connectionport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
	"github.com/jiva-studio/numen/libs/shared/rerank"
)

// RerankRows lists the rows of the Reranking setting of the core in the order of use, each with the name of
// its connection and its options.
type RerankRows interface {
	ListRows(owner, operation string) ([]modelcall.Row, error)
}

// reranker is what a rerank stage calls: the rows of the setting, the connections they name, the calls of
// the operation and the stored scores.
type reranker struct {
	calls   connectionport.ModelCalls
	rows    RerankRows
	resolve connectionport.ResolveConnection
	results OperationResults
	clock   machineport.Clock
	limits  searchquery.StageLimits
}

// rerankInput is what one rerank stage sends: the query, the instruction and the texts of the units, cut.
type rerankInput struct {
	query, instruction string
	texts              []string
	priority           modelcall.Priority
}

type rerankResult struct {
	scores []float64
	report searchquery.RerankReport
}

func (rr reranker) score(ctx context.Context, in rerankInput) (rerankResult, error) {
	rows, err := rr.rows.ListRows(settingsdomain.AppOwner, rerank.Operation)
	if err != nil {
		return rerankResult{}, err
	}
	if len(rows) == 0 {
		return rerankResult{}, searchquery.ErrNoReranker
	}
	var failures []searchquery.RerankFailure
	for _, row := range rows {
		res, err := rr.scoreWith(ctx, row, in)
		if ctxErr := ctx.Err(); ctxErr != nil {
			return rerankResult{}, ctxErr
		}
		if err == nil {
			return res, nil
		}
		failures = append(failures, newRerankFailure(row.ConnectionName, err))
	}
	return rerankResult{}, &searchquery.RerankError{Failures: failures}
}

const rerankBatchSize = 32

const (
	messageRerankFailed      = "searchQuery.rerankFailed"
	messageRerankUnavailable = "searchQuery.rerankFailed.unavailable"
)

var errUnavailable = errors.New("not available")

func newRerankFailure(name string, err error) searchquery.RerankFailure {
	failure := searchquery.RerankFailure{
		ConnectionName: name, Reason: err.Error(), Message: messageRerankFailed, Params: map[string]string{"name": name},
	}
	if errors.Is(err, errUnavailable) {
		failure.Message = messageRerankUnavailable
		return failure
	}
	if stopped, ok := errors.AsType[*connection.StoppedError](err); ok {
		failure.Reason, failure.Message = stopped.Reason, getRerankMessage(stopped.Code, stopped.Reason)
		return failure
	}
	// A rerank asks one row at a time, so the error holds the failure of that row.
	if failed, ok := errors.AsType[*connection.AllFailedError](err); ok && len(failed.Failures) > 0 {
		last := failed.Failures[len(failed.Failures)-1]
		failure.Reason, failure.Message = last.Reason, getRerankMessage(last.Code, last.Reason)
		return failure
	}
	failure.Params["reason"] = failure.Reason
	return failure
}

func getRerankMessage(code connection.FailureReason, reason string) string {
	switch code {
	case connection.FailureReasonRejectedKey:
		return "searchQuery.rerankFailed.rejectedKey"
	case connection.FailureReasonPaymentRequired:
		return "searchQuery.rerankFailed.paymentRequired"
	case connection.FailureReasonRateLimited:
		return "searchQuery.rerankFailed.rateLimited"
	case connection.FailureReasonInvalidRequest:
		return "searchQuery.rerankFailed.invalidRequest"
	case connection.FailureReasonUnavailable, connection.FailureReasonModelDownloading, connection.FailureReasonModelDownloadFailed,
		connection.FailureReasonModelDownloadNetwork, connection.FailureReasonModelDownloadStorage, connection.FailureReasonModelDownloadNoSpace:
	}
	switch reason {
	case connection.SkippedKeyMissing:
		return "searchQuery.rerankFailed.keyMissing"
	case connection.SkippedKeyStoreFailed:
		return "searchQuery.rerankFailed.keyStoreFailed"
	case connection.SkippedBusy:
		return "searchQuery.rerankFailed.busy"
	case connection.SkippedConnectionChanged:
		return "searchQuery.rerankFailed.connectionChanged"
	}
	return messageRerankUnavailable
}

func (rr reranker) scoreWith(ctx context.Context, row modelcall.Row, in rerankInput) (rerankResult, error) {
	resolved, err := rr.resolve(row.ConnectionID)
	if err != nil {
		return rerankResult{}, errUnavailable
	}
	recipe := operationresult.GetRerankRecipeHash(operationresult.RerankRecipe{
		Operation: rerank.Operation, Fingerprint: resolved.Fingerprint, ProviderVersion: resolved.PluginVersion,
		Options: row.Options, MaxRerankedBytes: rr.limits.MaxRerankedBytes,
	})
	hashes := make([]string, len(in.texts))
	for i, text := range in.texts {
		hashes[i] = operationresult.GetRerankInputHash(in.query, in.instruction, text)
	}
	stored, err := rr.results.FindResults(ctx, rerank.Operation, recipe, hashes, rr.clock.Now())
	if err != nil {
		return rerankResult{}, err
	}
	scores, missing := getStoredScores(hashes, stored)
	report := searchquery.RerankReport{
		ConnectionID: row.ConnectionID, ConnectionName: row.ConnectionName, Options: row.Options,
		SentCount: len(missing), ReusedCount: len(hashes) - len(missing),
	}
	if len(missing) == 0 {
		return rerankResult{scores: scores, report: report}, nil
	}
	if err := rr.callRow(ctx, row, in, missing, scores); err != nil {
		return rerankResult{}, err
	}
	outputs := make(map[string][]byte, len(missing))
	for _, i := range missing {
		outputs[hashes[i]] = operationresult.EncodeScore(scores[i])
	}
	if err := rr.results.SaveResults(ctx, rerank.Operation, recipe, outputs, rr.clock.Now()); err != nil {
		return rerankResult{}, err
	}
	return rerankResult{scores: scores, report: report}, nil
}

func getStoredScores(hashes []string, stored map[string][]byte) ([]float64, []int) {
	scores := make([]float64, len(hashes))
	var missing []int
	for i, hash := range hashes {
		output, found := stored[hash]
		score, err := operationresult.DecodeScore(output)
		if !found || err != nil {
			missing = append(missing, i)
			continue
		}
		scores[i] = score
	}
	return scores, missing
}

func (rr reranker) callRow(ctx context.Context, row modelcall.Row, in rerankInput, missing []int, scores []float64) error {
	for start := 0; start < len(missing); start += rerankBatchSize {
		if err := rr.callBatch(ctx, row, in, missing[start:min(start+rerankBatchSize, len(missing))], scores); err != nil {
			return err
		}
	}
	return nil
}

func (rr reranker) callBatch(ctx context.Context, row modelcall.Row, in rerankInput, missing []int, scores []float64) error {
	documents := make([]string, len(missing))
	for j, i := range missing {
		documents[j] = in.texts[i]
	}
	payload, err := rerank.EncodeRequest(in.query, in.instruction, documents)
	if err != nil {
		return err
	}
	done, err := rr.calls.Call(ctx, settingsdomain.AppOwner, modelcall.Request{
		Operation: rerank.Operation, Payload: payload,
		Priority:  in.priority,
		Preferred: &modelcall.PreferredRow{ConnectionID: row.ConnectionID, Options: row.Options, IsExclusive: true},
	}, func([]byte) error { return nil })
	if err != nil {
		return err
	}
	got, err := rerank.DecodeResult(done)
	if err != nil {
		return err
	}
	if len(got) != len(documents) {
		return fmt.Errorf("the service answered %d scores for %d passages", len(got), len(documents))
	}
	for j, i := range missing {
		scores[i] = got[j]
	}
	return nil
}
