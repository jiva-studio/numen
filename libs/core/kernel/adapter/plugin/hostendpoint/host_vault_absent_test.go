package hostendpoint_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/absent"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint"
	vaultapi "github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostvault"
	pluginsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/file"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vaultabsent"
)

const (
	guidePath    = "Books/Guide.pdf"
	guideContent = "the guide, page one"
)

func getGuideHash(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

// memoryStore is the plugin's folder in the store of a vault, held in memory.
type memoryStore struct {
	files map[string][]byte
	asked *string
}

func (s memoryStore) Read(_ context.Context, name string) ([]byte, error) {
	if content, ok := s.files[name]; ok {
		return content, nil
	}
	return nil, os.ErrNotExist
}

func (s memoryStore) List(context.Context) ([]pluginsdomain.StoreFile, error) { return nil, nil }

func (s memoryStore) Open(_ context.Context, name string) (io.ReadSeekCloser, int64, error) {
	content, ok := s.files[name]
	if !ok {
		return nil, 0, os.ErrNotExist
	}
	return readSeekCloser{bytes.NewReader(content)}, int64(len(content)), nil
}

type readSeekCloser struct{ *bytes.Reader }

func (readSeekCloser) Close() error { return nil }

// phoneVault is a vault on disk that lists absent files, served to a plugin.
type phoneVault struct {
	client hostendpoint.HostVaultClient
	root   string
	store  memoryStore
	vault  domain.Vault
	times  *absent.Repository
}

func newPhoneVault(t *testing.T, held map[string]string) phoneVault {
	t.Helper()
	v := vaulttest.NewVault(t, held)
	db, err := index.Open(t.Context(), indexfile.GetPath(t), index.DisableSync())
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, db)
	registry := db.Vaults().AbsentFiles()
	readers := vaultabsent.NewReaders(vaultreader.Readers{}, registry)
	writers := vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}
	store := memoryStore{files: map[string][]byte{}, asked: new(string)}
	storeReaders := func(_ domain.Vault, pluginID string) (vaultapi.StoreReader, error) {
		*store.asked = pluginID
		return store, nil
	}
	noIndex := func(context.Context, domain.Vault, []string) error { return nil }
	access := hostvault.NewAccess(
		hostvault.Session{GetCurrent: func() (domain.Vault, bool) { return v, true }},
		hostvault.Files{
			Stat:        file.NewHashFile(readers, writers),
			ReadFile:    file.NewReadFile(readers, writers),
			RangeReader: file.Read{Readers: readers},
		},
		hostvault.Writer{Absent: hostvault.NewAbsent(file.NewAbsent(file.AbsentDeps{
			Readers: readers, Registry: registry, Lists: registry, Times: registry, Writers: writers, Index: noIndex,
		}, storeReaders))},
		hostvault.Lookups{}, hostvault.Arranger{}, hostvault.Stores{},
	)
	return phoneVault{client: openReadEndpoint(t, access), root: v.Path, store: store, vault: v, times: registry}
}

func (p phoneVault) put(t *testing.T, content string) *v1.PutAbsentFilesResponse {
	t.Helper()
	res, err := p.client.PutAbsentFiles(t.Context(), connect.NewRequest(&v1.PutAbsentFilesRequest{Files: []*v1.HostAbsentFile{{
		Path: guidePath, Size: int64(len(content)), ModifiedUnixMs: 1_700_000_000_123, Hash: getGuideHash(content),
	}}}))
	if err != nil {
		t.Fatal(err)
	}
	return res.Msg
}

func (p phoneVault) hasBytes() bool {
	_, err := os.Stat(filepath.Join(p.root, filepath.FromSlash(guidePath)))
	return err == nil
}

func TestAnAbsentFileIsListed(t *testing.T) {
	p := newPhoneVault(t, nil)
	if res := p.put(t, guideContent); res.GetError() != 0 {
		t.Fatalf("the put was answered %v", res)
	}

	listed, err := p.client.ListAbsentFiles(t.Context(), connect.NewRequest(&v1.ListAbsentFilesRequest{}))
	if err != nil || len(listed.Msg.GetFiles()) != 1 || listed.Msg.GetFiles()[0].GetPath() != guidePath ||
		listed.Msg.GetFiles()[0].GetModifiedUnixMs() != 1_700_000_000_123 {
		t.Fatalf("the list was %v (%v)", listed.Msg, err)
	}
}

func TestAFileIsFilledFromTheStoreOfThePluginThatCalls(t *testing.T) {
	p := newPhoneVault(t, nil)
	p.put(t, guideContent)
	p.store.files["guide.part"] = []byte(guideContent)

	res, err := p.client.FillFile(t.Context(), connect.NewRequest(&v1.FillFileRequest{Path: guidePath, StoreName: "guide.part"}))

	if err != nil || res.Msg.GetError() != 0 {
		t.Fatalf("the fill was answered %v (%v)", res.Msg, err)
	}
	if got, readErr := os.ReadFile(filepath.Join(p.root, filepath.FromSlash(guidePath))); readErr != nil || string(got) != guideContent {
		t.Errorf("the vault holds %q (%v)", got, readErr)
	}
	if *p.store.asked != "md.numen.a" {
		t.Errorf("the store of %q was opened, want the plugin that called", *p.store.asked)
	}
}

func TestTheCallsOfAbsentFilesReturnTheirErrorCodes(t *testing.T) {
	differs := map[string]string{guidePath: "my own notes in a file"}
	for _, test := range []struct {
		name string
		held map[string]string
		call func(p phoneVault) (v1.ErrorCode, error)
		want v1.ErrorCode
	}{
		{"put over a file that differs", differs, func(p phoneVault) (v1.ErrorCode, error) {
			return p.put(t, guideContent).GetError(), nil
		}, v1.ErrorCode_ERROR_CODE_FILE_PRESENT},
		{"read of an absent file", nil, func(p phoneVault) (v1.ErrorCode, error) {
			p.put(t, guideContent)
			res, err := p.client.ReadFile(t.Context(), connect.NewRequest(&v1.ReadFileRequest{Path: guidePath}))
			return res.Msg.GetError(), err
		}, v1.ErrorCode_ERROR_CODE_FILE_ABSENT},
		{"fill with other bytes", nil, func(p phoneVault) (v1.ErrorCode, error) {
			p.put(t, guideContent)
			p.store.files["guide.part"] = []byte("damaged")
			res, err := p.client.FillFile(t.Context(), connect.NewRequest(&v1.FillFileRequest{Path: guidePath, StoreName: "guide.part"}))
			return res.Msg.GetError(), err
		}, v1.ErrorCode_ERROR_CODE_HASH_MISMATCH},
		{"evict a changed file", differs, func(p phoneVault) (v1.ErrorCode, error) {
			res, err := p.client.EvictFile(t.Context(), connect.NewRequest(&v1.EvictFileRequest{Path: guidePath, ExpectedHash: getGuideHash(guideContent)}))
			return res.Msg.GetError(), err
		}, v1.ErrorCode_ERROR_CODE_CHANGED},
	} {
		t.Run(test.name, func(t *testing.T) {
			code, err := test.call(newPhoneVault(t, test.held))
			if err != nil {
				t.Fatal(err)
			}
			if code != test.want {
				t.Errorf("the call returned %v, want %v", code, test.want)
			}
		})
	}
}

func TestAnEvictedFileIsListedAsAbsent(t *testing.T) {
	p := newPhoneVault(t, map[string]string{guidePath: guideContent})

	evicted, err := p.client.EvictFile(t.Context(), connect.NewRequest(&v1.EvictFileRequest{Path: guidePath, ExpectedHash: getGuideHash(guideContent)}))

	if err != nil || evicted.Msg.GetError() != 0 || p.hasBytes() {
		t.Fatalf("the eviction was answered %v (%v), bytes on disk: %v", evicted.Msg, err, p.hasBytes())
	}
	listed, err := p.client.ListAbsentFiles(t.Context(), connect.NewRequest(&v1.ListAbsentFilesRequest{}))
	if err != nil || len(listed.Msg.GetFiles()) != 1 {
		t.Errorf("the list after the eviction was %v (%v)", listed.Msg, err)
	}
}

func TestAHostWithoutAbsentFilesListsNone(t *testing.T) {
	_, client := newDiskVaults(t, nil)

	listed, err := client.ListAbsentFiles(t.Context(), connect.NewRequest(&v1.ListAbsentFilesRequest{}))

	if err != nil || len(listed.Msg.GetFiles()) != 0 {
		t.Errorf("got %v (%v), want an empty list", listed.Msg, err)
	}
}

func TestTheTimeOfACompleteListIsRecordedForThePluginThatCalls(t *testing.T) {
	p := newPhoneVault(t, nil)
	at := time.UnixMilli(1_700_000_000_123).UTC()

	res, err := p.client.CompleteAbsentFiles(t.Context(), connect.NewRequest(&v1.CompleteAbsentFilesRequest{CompleteUnixMs: at.UnixMilli()}))

	if err != nil || res.Msg.GetError() != 0 {
		t.Fatalf("the call was answered %v (%v)", res, err)
	}
	if times, err := p.times.ListCompleteTimes(t.Context(), p.vault); err != nil || len(times) != 1 || !times["md.numen.a"].Equal(at) {
		t.Errorf("the times are %v (%v), want %v of the plugin that called", times, err, at)
	}
}
