package modelcalls

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/connection"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/modelcall"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"

	"github.com/jiva-studio/numen/libs/core/kernel/port/connectionport"
)

// providerCall is what one operation does with a provider once the call to it is made.
type providerCall func(ctx context.Context, provider connectionport.Provider, call modelcall.ProviderCall) ([]byte, error)

// setAsideRow is a connection set aside in the call being carried out.
type setAsideRow struct {
	id           string
	name         string
	revision     int
	reason       connection.FailureReason
	isDiscovered bool
}

type rowOutcome struct {
	value    []byte
	name     string
	failure  *connection.Failure
	setAside *setAsideRow
	err      error
	isDone   bool
}

// openError is a provider that could not be started.
type openError struct{ err error }

func (e *openError) Error() string { return e.err.Error() }

// callRequest is what one call of a plugin asks for.
type callRequest struct {
	callerPluginID string
	operation      string
	priority       modelcall.Priority
	preferred      *modelcall.PreferredRow
	audioSourceID  string
}

func callRows(ctx context.Context, c *Calls, ask callRequest, do providerCall) ([]byte, error) {
	var none []byte
	rows, err := c.rows(ask.callerPluginID, ask.operation)
	if err != nil {
		return none, fmt.Errorf("read the rows of %s: %w", ask.callerPluginID, err)
	}
	rows = c.putUnavailableLast(putPreferredFirst(rows, ask.preferred))
	if len(rows) == 0 {
		return none, connection.ErrNoConnection
	}
	var failures []connection.Failure
	var setAside []setAsideRow
	for _, row := range rows {
		if err := ctx.Err(); err != nil {
			return none, err
		}
		outcome := tryRow(ctx, c, row, ask, do)
		if outcome.err != nil {
			return none, outcome.err
		}
		if outcome.isDone {
			c.reportSetAside(setAside, outcome.name)
			return outcome.value, nil
		}
		failures = append(failures, *outcome.failure)
		if outcome.setAside != nil {
			setAside = append(setAside, *outcome.setAside)
		}
	}
	return none, &connection.AllFailedError{Failures: failures}
}

func putPreferredFirst(rows []connection.Row, preferred *modelcall.PreferredRow) []connection.Row {
	if preferred == nil {
		return rows
	}
	index := slices.IndexFunc(rows, func(row connection.Row) bool { return row.ConnectionID == preferred.ConnectionID })
	if index < 0 && preferred.IsExclusive {
		return nil
	}
	if index < 0 {
		return rows
	}
	first := rows[index]
	first.Options = maps.Clone(preferred.Options)
	if first.Options == nil {
		first.Options = map[string]string{}
	}
	if preferred.IsExclusive {
		return []connection.Row{first}
	}
	return append([]connection.Row{first}, slices.Delete(slices.Clone(rows), index, index+1)...)
}

func (c *Calls) putUnavailableLast(rows []connection.Row) []connection.Row {
	var available, unavailable []connection.Row
	for _, row := range rows {
		if c.isUnavailable(row) {
			unavailable = append(unavailable, row)
		} else {
			available = append(available, row)
		}
	}
	return append(available, unavailable...)
}

func (c *Calls) isUnavailable(row connection.Row) bool {
	resolved, err := c.resolve(row.ConnectionID)
	if err != nil {
		return false
	}
	reason, isCooling := c.cooldown.Get(resolved.ID, resolved.Revision, c.clock.Now())
	return isCooling && reason == connection.FailureReasonUnavailable
}

// callServices is what a row call takes from Calls: a slot of its connection, the provider, the secrets and the
// route of the audio session it names.
type callServices interface {
	acquire(ctx context.Context, connectionID string, capacity int, priority modelcall.Priority) (func(), error)
	providers() connectionport.ProviderSource
	readConnectionSecrets(ctx context.Context, resolved connection.Resolution) (map[string]string, error)
	routeAudio(id, pluginID string) error
	dropAudio(id string)
}

// rowServices serves the row calls: the queues of the connections, the providers, the secrets and the audio routes.
type rowServices struct {
	queues      *queues
	source      connectionport.ProviderSource
	readSecrets connectionport.ReadConnectionSecrets
	audio       AudioRoutes
}

func (s *rowServices) acquire(ctx context.Context, connectionID string, capacity int, priority modelcall.Priority) (func(), error) {
	return s.queues.acquire(ctx, connectionID, capacity, priority)
}

func (s *rowServices) providers() connectionport.ProviderSource {
	return s.source
}

func (s *rowServices) readConnectionSecrets(ctx context.Context, resolved connection.Resolution) (map[string]string, error) {
	return s.readSecrets(ctx, resolved)
}

func (s *rowServices) routeAudio(id, pluginID string) error {
	return s.audio.Route(id, pluginID)
}

func (s *rowServices) dropAudio(id string) {
	s.audio.Drop(id)
}

// rowCall is one row being called: the connection as resolved, the secrets once they are read, and the
// operation to carry out. audioSourceID is the audio session the operation reads, empty for none.
type rowCall struct {
	calls         callServices
	resolved      connection.Resolution
	row           connection.Row
	do            providerCall
	priority      modelcall.Priority
	secrets       map[string]string
	audioSourceID string
}

func tryRow(ctx context.Context, c *Calls, row connection.Row, ask callRequest, do providerCall) rowOutcome {
	outcome, isStale := tryResolvedRow(ctx, c, row, ask, do)
	if isStale {
		outcome, _ = tryResolvedRow(ctx, c, row, ask, do)
	}
	return outcome
}

func tryResolvedRow(ctx context.Context, c *Calls, row connection.Row, ask callRequest, do providerCall) (rowOutcome, bool) {
	resolved, skip, err := c.checkRow(row, ask.operation)
	if err != nil {
		return rowOutcome{err: err}, false
	}
	if skip != nil {
		return rowOutcome{failure: skip}, false
	}
	ctx = plugin.WithPurpose(ctx, plugin.Purpose{
		Text: "lease.useConnection", Params: map[string]string{"operation": c.describeOperation(ask.operation), "name": resolved.Name},
	})
	call := &rowCall{calls: c.services, resolved: resolved, row: row, do: do, priority: ask.priority, audioSourceID: ask.audioSourceID}
	for tries := 1; ; tries++ {
		value, err := call.callOnce(ctx)
		if err == nil {
			c.handleAnswer(resolved.ID)
			return rowOutcome{value: value, name: resolved.Name, isDone: true}, false
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return rowOutcome{err: ctxErr}, false
		}
		decision := decideFailure(resolved, err)
		if decision.isCooling {
			c.cooldown.Start(resolved.ID, resolved.Revision, decision.reason, decision.retryAfter, c.clock.Now())
		}
		if decision.isSkipped || decision.err != nil {
			return rowOutcome{failure: decision.skip, err: decision.err}, decision.isStale
		}
		if tries == 1 && isRetried(decision.reason) {
			continue
		}
		c.cooldown.Start(resolved.ID, resolved.Revision, decision.reason, decision.retryAfter, c.clock.Now())
		return rowOutcome{
			failure:  &connection.Failure{ConnectionName: resolved.Name, Reason: decision.reason.String(), Code: decision.reason, RetryAfter: decision.retryAfter},
			setAside: &setAsideRow{id: resolved.ID, name: resolved.Name, revision: resolved.Revision, reason: decision.reason, isDiscovered: row.IsDiscovered},
		}, false
	}
}

func (c *Calls) checkRow(row connection.Row, operation string) (connection.Resolution, *connection.Failure, error) {
	resolved, err := c.resolve(row.ConnectionID)
	switch {
	case errors.Is(err, connection.ErrNotFound):
		return resolved, newSkip(row.ConnectionID, "connection missing"), nil
	case errors.Is(err, connection.ErrTypeUnavailable):
		return resolved, newSkip(row.ConnectionID, "type unavailable"), nil
	case err != nil:
		return resolved, nil, err
	}
	if !resolved.Declaration.HasOperation(operation) {
		return resolved, newSkip(resolved.Name, "the type does not serve "+operation), nil
	}
	now := c.clock.Now()
	if reason, isCooling := c.cooldown.Get(resolved.ID, resolved.Revision, now); isCooling && reason != connection.FailureReasonUnavailable {
		return resolved, &connection.Failure{
			ConnectionName: resolved.Name, Reason: reason.String(), Code: reason, RetryAfter: c.cooldown.GetWait(resolved.ID, resolved.Revision, now),
		}, nil
	}
	return resolved, nil, nil
}

func newSkip(name, reason string) *connection.Failure {
	return &connection.Failure{ConnectionName: name, Reason: reason, Code: connection.FailureReasonUnavailable}
}

// failureDecision is what a failed call means for its row.
type failureDecision struct {
	isSkipped  bool
	skip       *connection.Failure
	err        error
	reason     connection.FailureReason
	retryAfter time.Duration
	isCooling  bool
	isStale    bool
}

func decideFailure(resolved connection.Resolution, err error) failureDecision {
	var unavailable *openError
	var stopError *connection.StopError
	var tryNext *connection.TryNextError
	var consumer *consumerError
	var midStream *midStreamError
	switch {
	case errors.As(err, &consumer):
		return failureDecision{err: consumer.err}
	case errors.As(err, &midStream):
		return decideMidStreamFailure(resolved.Name, midStream.err)
	case errors.Is(err, errQueueTimeout):
		return failureDecision{isSkipped: true, skip: newSkip(resolved.Name, "busy")}
	case errors.As(err, &unavailable):
		return failureDecision{isSkipped: true, skip: newSkip(resolved.Name, connection.FailureReasonUnavailable.String())}
	case errors.Is(err, connection.ErrSecretMissing):
		return failureDecision{isSkipped: true, skip: newSkip(resolved.Name, "key missing")}
	case errors.Is(err, connection.ErrKeyStore):
		return failureDecision{isSkipped: true, skip: newSkip(resolved.Name, "key store failed")}
	case errors.Is(err, connection.ErrStaleRevision):
		return failureDecision{isSkipped: true, isStale: true, skip: newSkip(resolved.Name, "changed during the call")}
	case errors.As(err, &stopError):
		return failureDecision{err: &connection.StoppedError{ConnectionName: resolved.Name, Reason: stopError.Reason.String(), Code: stopError.Reason}}
	case errors.As(err, &tryNext):
		return failureDecision{reason: tryNext.Reason, retryAfter: tryNext.RetryAfter}
	}
	return failureDecision{reason: connection.FailureReasonUnavailable}
}

func isRetried(reason connection.FailureReason) bool {
	return reason == connection.FailureReasonUnavailable
}

func (r *rowCall) callOnce(ctx context.Context) ([]byte, error) {
	var none []byte
	if r.audioSourceID != "" {
		// A session that is not open is a request the next row cannot serve either.
		if err := r.calls.routeAudio(r.audioSourceID, r.resolved.PluginID); err != nil {
			return none, &connection.StopError{Reason: connection.FailureReasonInvalidRequest}
		}
	}
	freeSlot, err := r.calls.acquire(ctx, r.resolved.ID, r.resolved.ParallelRequests, r.priority)
	if err != nil {
		return none, err
	}
	defer freeSlot()
	provider, release, err := r.calls.providers().OpenProvider(ctx, r.resolved.PluginID)
	if err != nil {
		return none, &openError{err: err}
	}
	defer release()
	if r.secrets == nil {
		secrets, err := r.calls.readConnectionSecrets(ctx, r.resolved)
		if err != nil {
			return none, err
		}
		r.secrets = secrets
	}
	return r.do(ctx, provider, r.resolved.NewCall(r.secrets, r.row.Options))
}

func (c *Calls) reportSetAside(rows []setAsideRow, nextName string) {
	for _, one := range rows {
		if one.isDiscovered {
			continue
		}
		if c.cooldown.Claim(one.id, one.revision, one.reason) {
			c.notices(connection.SetAside{ConnectionID: one.id, ConnectionName: one.name, Reason: one.reason, NextName: nextName})
		}
	}
}

func (c *Calls) describeOperation(operation string) string {
	if c.titles == nil {
		return operation
	}
	return connection.GetOperationTitle(c.titles.ListOperationTitles(), operation)
}
