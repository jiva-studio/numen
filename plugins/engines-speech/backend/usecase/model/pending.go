package model

import (
	"context"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/language"
)

const retryInterval = time.Minute

// download holds the vaults waiting for a model and its detector, including downloads started by dictation.
type download struct {
	vaults      map[domain.VaultID]func(context.Context, domain.VaultID)
	ready       chan struct{}
	hasModel    bool
	hasDetector bool
}

// CheckPending checks a batch before it starts and resumes the vault after a missing model arrives.
func (f *Files) CheckPending(ctx context.Context, spoken language.Language, vault domain.VaultID, resume func(context.Context, domain.VaultID)) bool {
	f.mu.Lock()
	if f.isClosed() || ctx.Err() != nil {
		f.mu.Unlock()
		return false
	}
	id := spoken.Model
	if pending := f.pending[id]; pending != nil {
		pending.vaults[vault] = resume
		f.mu.Unlock()
		return false
	}
	pending := &download{vaults: map[domain.VaultID]func(context.Context, domain.VaultID){}, ready: make(chan struct{}), hasModel: false, hasDetector: false}
	f.pending[id] = pending
	f.wg.Add(1)
	f.mu.Unlock()

	files := f.startFetches(ctx, []string{id, language.Detector})
	_, err := waitForFiles(ctx, files, f.clock.StartTimer(lookupTime))
	if err == nil {
		f.resumeVaults(ctx, id)
		f.wg.Done()
		return true
	}
	f.mu.Lock()
	if ctx.Err() == nil {
		pending.vaults[vault] = resume
	}
	if len(pending.vaults) == 0 {
		delete(f.pending, id)
		f.mu.Unlock()
		f.wg.Done()
		return false
	}
	f.mu.Unlock()
	go f.waitForDownload(ctx, id, pending, files)
	return false
}

func (f *Files) waitForDownload(parent context.Context, id string, pending *download, files []*fetch) {
	defer f.wg.Done()
	ctx, cancel := f.withClosing(parent)
	defer cancel()
	for {
		if _, err := waitForFiles(ctx, files, nil); err == nil {
			f.resumeVaults(ctx, id)
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-pending.ready:
			f.resumeVaults(ctx, id)
			return
		case <-f.clock.StartTimer(retryInterval):
			files = f.startFetches(ctx, []string{id, language.Detector})
		}
	}
}

func (f *Files) notifyDownload(id string) {
	for modelID, pending := range f.pending {
		if pending.hasModel && pending.hasDetector {
			continue
		}
		pending.hasModel = pending.hasModel || id == modelID
		pending.hasDetector = pending.hasDetector || id == language.Detector
		if pending.hasModel && pending.hasDetector {
			close(pending.ready)
		}
	}
}

func (f *Files) resumeVaults(parent context.Context, id string) {
	f.mu.Lock()
	waiting := f.pending[id].vaults
	delete(f.pending, id)
	f.mu.Unlock()
	for vault, resume := range waiting {
		if !f.isClosed() {
			f.wg.Go(func() {
				ctx, cancel := f.withClosing(parent)
				defer cancel()
				resume(ctx, vault)
			})
		}
	}
}

func (f *Files) isClosed() bool {
	select {
	case <-f.closing:
		return true
	default:
		return false
	}
}
