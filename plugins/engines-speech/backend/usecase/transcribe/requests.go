package transcribe

import (
	"context"
	"errors"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/transcript"
)

// requestsFile is the file of the plugin's store folder the transcriptions people asked for are kept in until they end.
const requestsFile = "requests.json"

// requests keeps the transcriptions people asked for. A request that cannot be kept still runs, and is not resumed.
type requests struct {
	mu       sync.Mutex
	getVault func(domain.VaultID) Vault
	format   Format
	report   func(what string, err error)
}

func newRequests(deps Deps) *requests {
	return &requests{mu: sync.Mutex{}, getVault: deps.GetVault, format: deps.Format, report: deps.Report}
}

func (r *requests) list(ctx context.Context, vault domain.VaultID) (map[string]transcript.Request, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.read(ctx, vault)
}

func (r *requests) add(ctx context.Context, vault domain.VaultID, path string, request transcript.Request) {
	r.change(ctx, vault, func(kept map[string]transcript.Request) { kept[path] = request })
}

func (r *requests) remove(ctx context.Context, vault domain.VaultID, path string) {
	r.change(ctx, vault, func(kept map[string]transcript.Request) { delete(kept, path) })
}

func (r *requests) change(ctx context.Context, vault domain.VaultID, apply func(map[string]transcript.Request)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	kept, err := r.read(ctx, vault)
	if err != nil {
		r.report("read the requested transcriptions", err)
		return
	}
	apply(kept)
	if err := r.write(ctx, vault, kept); err != nil {
		r.report("keep the requested transcriptions", err)
	}
}

func (r *requests) read(ctx context.Context, vault domain.VaultID) (map[string]transcript.Request, error) {
	raw, err := r.getVault(vault).Folder.Read(ctx, requestsFile)
	if errors.Is(err, host.ErrNotExist) {
		return map[string]transcript.Request{}, nil
	}
	if err != nil {
		return nil, err
	}
	return r.format.ParseRequests(raw)
}

func (r *requests) write(ctx context.Context, vault domain.VaultID, kept map[string]transcript.Request) error {
	folder := r.getVault(vault).Folder
	if len(kept) == 0 {
		return folder.Delete(ctx, requestsFile)
	}
	raw, err := r.format.EncodeRequests(kept)
	if err != nil {
		return err
	}
	return folder.Write(ctx, requestsFile, raw)
}
