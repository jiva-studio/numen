// Package requests keeps the transcriptions people asked for until they end, so they start again after a restart.
package requests

import (
	"context"
	"errors"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/transcript"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/ports"
)

// requestsFile is the file of the plugin's store folder the transcriptions people asked for are kept in until they end.
const requestsFile = "requests.json"

// Format is the content of requestsFile.
type Format interface {
	// ParseRequests returns the requests the content keeps, by the path of the recording.
	ParseRequests(raw []byte) (map[string]transcript.Request, error)
	EncodeRequests(requests map[string]transcript.Request) ([]byte, error)
}

// Requests keeps the requests of each vault in its folder. A request that cannot be kept still runs, and is not resumed.
type Requests struct {
	mu        sync.Mutex
	getFolder func(domain.VaultID) ports.Folder
	format    Format
	report    func(what string, err error)
}

// New returns the requests kept in the folders. report receives the failures to keep one.
func New(getFolder func(domain.VaultID) ports.Folder, format Format, report func(what string, err error)) *Requests {
	return &Requests{mu: sync.Mutex{}, getFolder: getFolder, format: format, report: report}
}

// List returns the requests of the vault by the path of the recording.
func (r *Requests) List(ctx context.Context, vault domain.VaultID) (map[string]transcript.Request, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.read(ctx, vault)
}

// Add keeps the request for the recording.
func (r *Requests) Add(ctx context.Context, vault domain.VaultID, path string, request transcript.Request) {
	r.change(ctx, vault, func(kept map[string]transcript.Request) { kept[path] = request })
}

// Remove ends the request for the recording.
func (r *Requests) Remove(ctx context.Context, vault domain.VaultID, path string) {
	r.change(ctx, vault, func(kept map[string]transcript.Request) { delete(kept, path) })
}

func (r *Requests) change(ctx context.Context, vault domain.VaultID, apply func(map[string]transcript.Request)) {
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

func (r *Requests) read(ctx context.Context, vault domain.VaultID) (map[string]transcript.Request, error) {
	raw, err := r.getFolder(vault).Read(ctx, requestsFile)
	if errors.Is(err, host.ErrNotExist) {
		return map[string]transcript.Request{}, nil
	}
	if err != nil {
		return nil, err
	}
	return r.format.ParseRequests(raw)
}

func (r *Requests) write(ctx context.Context, vault domain.VaultID, kept map[string]transcript.Request) error {
	folder := r.getFolder(vault)
	if len(kept) == 0 {
		return folder.Delete(ctx, requestsFile)
	}
	raw, err := r.format.EncodeRequests(kept)
	if err != nil {
		return err
	}
	return folder.Write(ctx, requestsFile, raw)
}
