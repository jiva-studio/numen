package editor

import (
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexgeneration"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/windowsession"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// IndexSessions opens the indexing of each vault the window shows.
type IndexSessions struct {
	worker *indexing.Worker
}

// NewIndexSessions returns the sessions over one worker, which every vault the window shows shares.
func NewIndexSessions(worker *indexing.Worker) IndexSessions {
	return IndexSessions{worker: worker}
}

// OpenIndexSession directs the writes committed from now on to v; its run lasts until its context ends.
func (s IndexSessions) OpenIndexSession(v domain.Vault) windowsession.IndexSession {
	run, reportVersionsChanged := s.worker.OpenSession(v)
	return windowsession.IndexSession{
		Run: func(ctx context.Context, rebuild bool, read windowsession.ReadNotes) {
			run(ctx, rebuild, read)
		},
		ReportVersionsChanged: reportVersionsChanged,
	}
}

// VaultStarts starts the walk and the watch of each vault the window shows.
type VaultStarts struct {
	start *indexing.StartVault
}

// NewVaultStarts returns the starts over the use case.
func NewVaultStarts(start *indexing.StartVault) VaultStarts {
	return VaultStarts{start: start}
}

// StartVault starts the walk and the watch of v.
func (s VaultStarts) StartVault(
	ctx context.Context, v domain.Vault, rebuild bool, report windowsession.Reporters,
) windowsession.StartedPasses {
	var changed func(indexing.VaultChanges)
	if report.NotifyChanged != nil {
		changed = func(m indexing.VaultChanges) { report.NotifyChanged(m.Paths, m.Assets, m.ShouldReload) }
	}
	return windowsession.StartedPasses(s.start.Execute(ctx, v, rebuild, changed, report.Failed))
}

// IndexChanges tells the plugins of the window that indexing changed the index of a vault, once the generation
// of that index has moved on.
type IndexChanges struct {
	generations *indexgeneration.Generations
	events      *Events
}

// NewIndexChanges returns the changes over the generations of the indexes and the events of the window.
func NewIndexChanges(generations *indexgeneration.Generations, events *Events) IndexChanges {
	return IndexChanges{generations: generations, events: events}
}

// ReportIndexChanged moves the generation of the index of v on and tells the plugins.
func (c IndexChanges) ReportIndexChanged(ctx context.Context, v domain.Vault) {
	c.generations.BumpGeneration(v.ID)
	c.events.EmitIndexChanged(ctx, v)
}
