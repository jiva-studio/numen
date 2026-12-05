package refresh

import (
	"context"
	"errors"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/domain/resultcache"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/searchnote"
)

// target is what a run of a note as it reads now produces a record from: its definition, the problems of
// the note counted from the first line of its query, and the hash of its query.
type target struct {
	definition searchnote.Definition
	problems   []resultcache.Problem
	queryHash  string
}

func readTarget(stat domain.FileStat, raw []byte) target {
	definition, problems := searchnote.Read(stat, raw)
	return target{definition: definition, problems: convertProblems(problems), queryHash: resultcache.HashText(definition.Query)}
}

func convertProblems(problems []searchnote.Problem) []resultcache.Problem {
	converted := make([]resultcache.Problem, len(problems))
	for i, problem := range problems {
		converted[i] = resultcache.Problem{Line: problem.Line, Column: problem.Column, EndLine: 0, EndColumn: 0, Message: problem.Message}
	}
	return converted
}

func isChanged(want target, record resultcache.Record) bool {
	return want.queryHash != record.QueryHash
}

func getLastRun(record resultcache.Record) time.Time {
	if record.FailedAt != nil && record.FailedAt.After(record.ComputedAt) {
		return *record.FailedAt
	}
	return record.ComputedAt
}

func getCooldownEnd(record resultcache.Record, settings Settings) time.Time {
	return getLastRun(record).Add(time.Duration(settings.RefreshMinutes) * time.Minute)
}

func getRunTime(record resultcache.Record, settings Settings, isWatched bool) time.Time {
	cooldownEnd := getCooldownEnd(record, settings)
	if !isWatched {
		return cooldownEnd
	}
	debounceStart := getLastRun(record)
	if record.StaleSince != nil && record.StaleSince.After(debounceStart) {
		debounceStart = *record.StaleSince
	}
	if debounceEnd := debounceStart.Add(staleDebounce); debounceEnd.Before(cooldownEnd) {
		return debounceEnd
	}
	return cooldownEnd
}

func readRecord(ctx context.Context, vault Vault, name string) (resultcache.Record, bool, error) {
	raw, err := vault.Store.Read(ctx, name)
	if errors.Is(err, host.ErrNotExist) {
		return resultcache.Record{}, false, nil
	}
	if err != nil {
		return resultcache.Record{}, false, err
	}
	record, ok := vault.Records.Decode(raw)
	return record, ok, nil
}
