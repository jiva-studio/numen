package vault

import (
	"context"
	"errors"
	"io/fs"
	"math"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

type recordedStorage struct {
	Storage
	pluginID, name string
	content        []byte
	err            error
}

func (s *recordedStorage) ReadCache(_ context.Context, pluginID, name string) ([]byte, bool, error) {
	s.pluginID, s.name = pluginID, name
	return s.content, true, s.err
}

func (s *recordedStorage) WriteCache(_ context.Context, pluginID, name string, content []byte) error {
	s.pluginID, s.name, s.content = pluginID, name, content
	return s.err
}

func TestCacheOperationsUseTheAuthenticatedPluginAndReportFailures(t *testing.T) {
	t.Parallel()
	store := &recordedStorage{}
	handler := cacheCalls{createFileCalls(getCaller(), &Access{Storage: store}).calls}
	ctx := t.Context()
	written, err := handler.WriteCache(ctx, connect.NewRequest(&v1.WriteCacheRequest{Name: "index", Content: []byte("cached")}))
	if err != nil || written.Msg.GetError() != 0 || store.pluginID != getCaller().id || store.name != "index" || string(store.content) != "cached" {
		t.Errorf("write = %v, %v, store = %+v", written, err, store)
	}
	read, err := handler.ReadCache(ctx, connect.NewRequest(&v1.ReadCacheRequest{Name: "index"}))
	if err != nil || !read.Msg.GetIsFound() || string(read.Msg.GetContent()) != "cached" {
		t.Errorf("read = %v, %v", read, err)
	}
	store.err = fs.ErrNotExist
	read, err = handler.ReadCache(ctx, connect.NewRequest(&v1.ReadCacheRequest{Name: "index"}))
	if err != nil || read.Msg.GetError() != v1.ErrorCode_ERROR_CODE_NOT_FOUND || read.Msg.GetIsFound() || len(read.Msg.GetContent()) != 0 {
		t.Errorf("failed read = %v, %v", read, err)
	}
	handler.auth = stranger{}
	if _, err := handler.ReadCache(ctx, connect.NewRequest(&v1.ReadCacheRequest{})); err == nil {
		t.Error("anonymous cache read succeeded")
	}
	if _, err := handler.WriteCache(ctx, connect.NewRequest(&v1.WriteCacheRequest{})); err == nil {
		t.Error("anonymous cache write succeeded")
	}
}

type recordedAbsent struct {
	AbsentFiles
	pluginID string
	files    []vaultdomain.AbsentFile
	at       time.Time
	err      error
}

func (a *recordedAbsent) PutAbsentFiles(_ context.Context, pluginID string, files []vaultdomain.AbsentFile) error {
	a.pluginID, a.files = pluginID, files
	return a.err
}

func (a *recordedAbsent) ListAbsentFiles(context.Context) ([]vaultdomain.AbsentFile, error) {
	return a.files, a.err
}

func (a *recordedAbsent) CompleteAbsentFiles(_ context.Context, pluginID string, at time.Time) error {
	a.pluginID, a.at = pluginID, at
	return a.err
}

func TestAbsentFilesRoundTripMetadataAndCompletionTime(t *testing.T) {
	t.Parallel()
	absent := &recordedAbsent{}
	handler := absentCalls{createFileCalls(getCaller(), &Access{Absent: absent}).calls}
	ctx := t.Context()
	file := &v1.HostAbsentFile{Path: "a.md", Size: 12, Hash: "hash", ModifiedUnixMs: 1234}
	written, err := handler.PutAbsentFiles(ctx, connect.NewRequest(&v1.PutAbsentFilesRequest{Files: []*v1.HostAbsentFile{file}}))
	if err != nil || written.Msg.GetError() != 0 || absent.pluginID != getCaller().id || len(absent.files) != 1 || absent.files[0].Mtime.UnixMilli() != 1234 {
		t.Errorf("put = %v, %v, files = %+v", written, err, absent.files)
	}
	page, err := handler.ListAbsentFiles(ctx, connect.NewRequest(&v1.ListAbsentFilesRequest{}))
	if err != nil || len(page.Msg.GetFiles()) != 1 || page.Msg.GetFiles()[0].GetPath() != file.GetPath() ||
		page.Msg.GetFiles()[0].GetHash() != file.GetHash() || page.Msg.GetFiles()[0].GetSize() != file.GetSize() ||
		page.Msg.GetFiles()[0].GetModifiedUnixMs() != file.GetModifiedUnixMs() {
		t.Errorf("list = %v, %v", page, err)
	}
	complete, err := handler.CompleteAbsentFiles(ctx, connect.NewRequest(&v1.CompleteAbsentFilesRequest{CompleteUnixMs: 4321}))
	if err != nil || complete.Msg.GetError() != 0 || absent.at.UnixMilli() != 4321 || absent.pluginID != getCaller().id {
		t.Errorf("completion = %v, %v, at %v", complete, err, absent.at)
	}
	absent.err = vaultdomain.ErrFileAbsent
	page, err = handler.ListAbsentFiles(ctx, connect.NewRequest(&v1.ListAbsentFilesRequest{}))
	if err != nil || page.Msg.GetError() != v1.ErrorCode_ERROR_CODE_FILE_ABSENT || len(page.Msg.GetFiles()) != 0 {
		t.Errorf("failed listing = %v, %v", page, err)
	}
}

func TestAbsentFileServiceDistinguishesNoVaultAndNoProvider(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	handler := absentCalls{createFileCalls(getCaller(), nil).calls}
	page, err := handler.ListAbsentFiles(ctx, connect.NewRequest(&v1.ListAbsentFilesRequest{}))
	if err != nil || page.Msg.GetError() != noVault {
		t.Errorf("missing vault = %v, %v", page, err)
	}
	handler.source = shownAccess{access: &Access{}}
	page, err = handler.ListAbsentFiles(ctx, connect.NewRequest(&v1.ListAbsentFilesRequest{}))
	if err != nil || page.Msg.GetError() != 0 || len(page.Msg.GetFiles()) != 0 {
		t.Errorf("empty vault = %v, %v", page, err)
	}
	if _, err := handler.FillFile(ctx, connect.NewRequest(&v1.FillFileRequest{})); connect.CodeOf(err) != connect.CodeUnimplemented || !errors.Is(err, errNoAbsentFiles) {
		t.Errorf("fill = %v, want unavailable provider", err)
	}
}

type recordedFileReader struct {
	FileReader
	err    error
	length int
}

func (r *recordedFileReader) StatFile(_ context.Context, path string) (domain.FileStat, error) {
	return domain.FileStat{Path: path, Kind: domain.KindNote, Hash: "hash", Size: 4}, r.err
}

func (r *recordedFileReader) Read(ctx context.Context, path string) ([]byte, domain.FileStat, error) {
	stat, err := r.StatFile(ctx, path)
	return []byte("data"), stat, err
}

func (r *recordedFileReader) ReadRange(ctx context.Context, path string, start, length int) (plugin.FileRange, error) {
	r.length = length
	stat, err := r.StatFile(ctx, path)
	return plugin.FileRange{Text: "at", Stat: stat, Start: start}, err
}

func TestFileReadRespectsRequestedRangeAndReportsErrors(t *testing.T) {
	t.Parallel()
	reader := &recordedFileReader{}
	handler := createFileCalls(getCaller(), &Access{Files: reader})
	ctx := t.Context()
	stat, err := handler.StatFile(ctx, connect.NewRequest(&v1.StatFileRequest{Path: "a.md"}))
	if err != nil || !stat.Msg.GetStat().GetIsNote() || stat.Msg.GetStat().GetHash() != "hash" {
		t.Errorf("stat = %v, %v", stat, err)
	}
	read, err := handler.ReadFile(ctx, connect.NewRequest(&v1.ReadFileRequest{Path: "a.md"}))
	if err != nil || string(read.Msg.GetContent()) != "data" || read.Msg.GetStat().GetPath() != "a.md" {
		t.Errorf("read = %v, %v", read, err)
	}
	length := int64(math.MaxInt64)
	read, err = handler.ReadFile(ctx, connect.NewRequest(&v1.ReadFileRequest{Path: "a.md", Start: 1, Length: &length}))
	if err != nil || read.Msg.GetStart() != 1 || string(read.Msg.GetContent()) != "at" || reader.length != math.MaxInt32 {
		t.Errorf("range = %v, %v, length %d", read, err, reader.length)
	}
	negative := int64(-1)
	for _, req := range []*v1.ReadFileRequest{{Start: -1, Length: &length}, {Length: &negative}} {
		reader.length = 0
		response, err := handler.ReadFile(ctx, connect.NewRequest(req))
		if response != nil || connect.CodeOf(errors.Unwrap(err)) != connect.CodeInvalidArgument || reader.length != 0 {
			t.Errorf("invalid range = %v, %v, read length = %d", response, err, reader.length)
		}
	}
	reader.err = edit.ErrStale
	read, err = handler.ReadFile(ctx, connect.NewRequest(&v1.ReadFileRequest{Path: "a.md"}))
	if err != nil || read.Msg.GetError() != v1.ErrorCode_ERROR_CODE_CONFLICT || len(read.Msg.GetContent()) != 0 {
		t.Errorf("failed read = %v, %v", read, err)
	}
}
