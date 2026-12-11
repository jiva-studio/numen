package link

import (
	"bytes"
	"context"
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock/clocktest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/address"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/fetch"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/linkrecord"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/internal/adapter/linkjson"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/internal/adapter/playerpage"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/internal/adapter/random"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/ports"
)

func TestTheSameAddressInAnotherVaultIsOtherWork(t *testing.T) {
	c := newClaims()
	physics := Link{Vault: "Physics", Key: "k1"}
	chemistry := Link{Vault: "Chemistry", Key: "k1"}

	if !c.claim(physics) || !c.claim(chemistry) {
		t.Fatal("a fetch of one address in a second vault waits for the first")
	}
	if c.claim(physics) {
		t.Error("a second fetch of one address in one vault is let run")
	}
	c.release(physics)
	if !c.claim(physics) {
		t.Error("a released fetch is still held")
	}
	c.release(physics)
	if err := c.waitClaim(t.Context(), physics); err != nil {
		t.Fatal(err)
	}
	if c.claim(physics) {
		t.Error("waitClaim did not record the running claim")
	}
	c.release(physics)
}

type hookStore struct {
	*hosttest.Store
	mu        sync.Mutex
	withVault domain.VaultID
	readErr   func(name string) error
	writeErr  func(name string) error
	appendErr func(name string) error
	deleteErr func(name string) error
	listErr   func(call int) error
	renameErr error
	listCalls int
}

func (s *hookStore) setWithVault(id domain.VaultID) {
	s.mu.Lock()
	s.withVault = id
	s.mu.Unlock()
}

func (s *hookStore) getWithVault() domain.VaultID {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.withVault
}

func (s *hookStore) Read(ctx context.Context, name string) ([]byte, error) {
	if s.readErr != nil {
		if err := s.readErr(name); err != nil {
			return nil, err
		}
	}
	return s.Store.Read(ctx, name)
}

func (s *hookStore) Write(ctx context.Context, name string, data []byte) error {
	if s.writeErr != nil {
		if err := s.writeErr(name); err != nil {
			return err
		}
	}
	return s.Store.Write(ctx, name, data)
}

func (s *hookStore) Append(ctx context.Context, name string, data []byte) error {
	if s.appendErr != nil {
		if err := s.appendErr(name); err != nil {
			return err
		}
	}
	return s.Store.Append(ctx, name, data)
}

func (s *hookStore) Delete(ctx context.Context, name string) error {
	if s.deleteErr != nil {
		if err := s.deleteErr(name); err != nil {
			return err
		}
	}
	return s.Store.Delete(ctx, name)
}

func (s *hookStore) List(ctx context.Context) ([]host.StoreFile, error) {
	s.mu.Lock()
	s.listCalls++
	calls := s.listCalls
	s.mu.Unlock()
	if s.listErr != nil {
		if err := s.listErr(calls); err != nil {
			return nil, err
		}
	}
	return s.Store.List(ctx)
}

func (s *hookStore) Rename(ctx context.Context, from, to string) error {
	if s.renameErr != nil {
		return s.renameErr
	}
	return s.Store.Rename(ctx, from, to)
}

type hookTexts struct {
	Texts
	fake      *hosttest.Texts
	mu        sync.Mutex
	withVault domain.VaultID
	putErr    error
}

func (x *hookTexts) setWithVault(id domain.VaultID) {
	x.mu.Lock()
	x.withVault = id
	x.mu.Unlock()
}

func (x *hookTexts) getWithVault() domain.VaultID {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.withVault
}

func (x *hookTexts) PutVersion(ctx context.Context, req host.TextPut) (domain.TextVersion, error) {
	if x.putErr != nil {
		return domain.TextVersion{}, x.putErr
	}
	return x.Texts.PutVersion(ctx, req)
}

type hookVault struct {
	*hosttest.Vault
	getVaultErr error
	readErr     func(path string) error
	writeErr    error
	scanErr     error
	getPathsErr error
}

func (v *hookVault) GetVault(ctx context.Context) (domain.Vault, error) {
	if v.getVaultErr != nil {
		return domain.Vault{}, v.getVaultErr
	}
	return v.Vault.GetVault(ctx)
}

func (v *hookVault) Read(ctx context.Context, path string) ([]byte, domain.FileStat, error) {
	if v.readErr != nil {
		if err := v.readErr(path); err != nil {
			return nil, domain.FileStat{}, err
		}
	}
	return v.Vault.Read(ctx, path)
}

func (v *hookVault) Write(ctx context.Context, path string, content []byte, baseline domain.FileStat) (domain.FileStat, error) {
	if v.writeErr != nil {
		return domain.FileStat{}, v.writeErr
	}
	return v.Vault.Write(ctx, path, content, baseline)
}

func (v *hookVault) Scan(ctx context.Context, paths []string) error {
	if v.scanErr != nil {
		return v.scanErr
	}
	return v.Vault.Scan(ctx, paths)
}

func (v *hookVault) ListPathsOfType(ctx context.Context, noteType domain.NoteType) ([]string, error) {
	if v.getPathsErr != nil {
		return nil, v.getPathsErr
	}
	return v.Vault.ListPathsOfType(ctx, noteType)
}

type hookQueue struct {
	host.Queue
	mu         sync.Mutex
	enqueueErr error
	releaseErr error
	reportErr  error
	finishErr  error
	tasks      []host.Task
	finishCtx  context.Context
}

type hookTurn struct {
	host.Turn
	releaseErr error
}

func (t hookTurn) Release() error {
	return errors.Join(t.Turn.Release(), t.releaseErr)
}

func (q *hookQueue) EnqueueWork(ctx context.Context, work host.Work) (host.Turn, error) {
	if q.enqueueErr != nil {
		return nil, q.enqueueErr
	}
	turn, err := q.Queue.EnqueueWork(ctx, work)
	if err != nil {
		return nil, err
	}
	return hookTurn{Turn: turn, releaseErr: q.releaseErr}, nil
}

func (q *hookQueue) ReportTask(ctx context.Context, task host.Task) error {
	q.mu.Lock()
	q.tasks = append(q.tasks, task)
	reportErr := q.reportErr
	q.mu.Unlock()
	if reportErr != nil {
		return reportErr
	}
	return q.Queue.ReportTask(ctx, task)
}

func (q *hookQueue) FinishTask(ctx context.Context, id string) error {
	q.mu.Lock()
	q.finishCtx = ctx
	finishErr := q.finishErr
	q.mu.Unlock()
	if finishErr != nil {
		return finishErr
	}
	return q.Queue.FinishTask(ctx, id)
}

type stubFetcher struct {
	canCopy   bool
	meta      fetch.Metadata
	metaErr   error
	text      fetch.Text
	textErr   error
	copyRes   fetch.Copy
	copyBytes []byte
	copyErr   error
	downloads int
	onText    func(ctx context.Context) (fetch.Text, error)
}

func (f *stubFetcher) CanCopy(string) bool { return f.canCopy }

func (f *stubFetcher) GetDownloadModel(context.Context, string) fetch.Model {
	return fetch.Model{Tool: "tool", Version: "v2", Producer: "captions"}
}

func (f *stubFetcher) GetMetadata(context.Context, string) (fetch.Metadata, error) {
	return f.meta, f.metaErr
}

func (f *stubFetcher) GetText(ctx context.Context, _ string, _ fetch.PreferredCaptions) (fetch.Text, error) {
	if f.onText != nil {
		return f.onText(ctx)
	}
	return f.text, f.textErr
}

func (f *stubFetcher) Download(_ context.Context, _ string, _ fetch.Media, into io.Writer) (fetch.Copy, error) {
	f.downloads++
	if len(f.copyBytes) > 0 {
		if _, err := into.Write(f.copyBytes); err != nil {
			return fetch.Copy{}, err
		}
	}
	return f.copyRes, f.copyErr
}

func TestFolderOperationsAndErrorBranches(t *testing.T) {
	ctx := t.Context()
	if got := getKind(fetch.Text{}); got != kindArticle {
		t.Errorf("getKind(empty) = %q, want %q", got, kindArticle)
	}
	if got := getKind(fetch.Text{Cues: []fetch.Cue{{Text: "one"}}}); got != kindCaptions {
		t.Errorf("getKind(1 cue) = %q, want %q", got, kindCaptions)
	}

	v := hosttest.New("Vault")
	hs := &hookStore{Store: v.Store()}
	f := records{store: Folder{Files: hs, Writer: hs}, files: linkjson.Codec{}}
	copies := folder{store: Folder{Files: hs, Writer: hs}}

	rec, ok, err := f.findRecord(ctx, "missing")
	if err != nil || ok || rec != (linkrecord.Record{}) {
		t.Errorf("findRecord(missing) = %+v, %v, %v", rec, ok, err)
	}

	boom := errors.New("boom")
	hs.readErr = func(string) error { return boom }
	if _, ok, err := f.findRecord(ctx, "k"); !errors.Is(err, boom) || ok {
		t.Errorf("findRecord(error) = %v, %v", ok, err)
	}
	hs.readErr = nil

	if err := f.writeRecord(ctx, "k", linkrecord.Record{Address: "https://a.example", Kind: kindArticle}); err != nil {
		t.Fatal(err)
	}
	rec, ok, err = f.findRecord(ctx, "k")
	if err != nil || !ok || rec.Address != "https://a.example" {
		t.Errorf("findRecord(present) = %+v, %v, %v", rec, ok, err)
	}

	hs.writeErr = func(string) error { return boom }
	if err := f.writeText(ctx, "k", []domain.TextSegment{{Text: "hi"}}, rec); !errors.Is(err, boom) {
		t.Errorf("writeText(error) = %v", err)
	}
	hs.writeErr = nil

	if err := hs.Write(ctx, "bad.json", []byte("{invalid")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.findRecord(ctx, "bad"); err == nil {
		t.Error("findRecord(invalid json) succeeded")
	}

	hs.listErr = func(int) error { return boom }
	if _, ok, err := copies.findCopy(ctx, "h1", fetch.MediaVideo); !errors.Is(err, boom) || ok {
		t.Errorf("findCopy(error) = %v, %v", ok, err)
		if _, err := copies.listCopies(ctx, "h1"); !errors.Is(err, boom) {
			t.Errorf("listCopies(list error) = %v", err)
		}
	}
	hs.listErr = nil

	found, ok, err := copies.findCopy(ctx, "h1", fetch.MediaVideo)
	if err != nil || ok || found != (host.StoreFile{}) {
		t.Errorf("findCopy(empty) = %+v, %v, %v", found, ok, err)
	}

	if err := hs.Write(ctx, "000_other.txt", []byte("x")); err != nil {
		t.Fatal(err)
	}
	if err := hs.Write(ctx, "h1.json", []byte("{}")); err != nil {
		t.Fatal(err)
	}
	if err := hs.Write(ctx, "h1.part", []byte("part")); err != nil {
		t.Fatal(err)
	}
	if err := hs.Write(ctx, "h1.video.txt", []byte("not-a-media-ext")); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := copies.findCopy(ctx, "h1", fetch.MediaVideo); err != nil || ok {
		t.Errorf("findCopy(non-media ext) = %v, %v, want false", ok, err)
	}
	if err := hs.Write(ctx, "h1.video.mp4", []byte("mp4")); err != nil {
		t.Fatal(err)
	}
	found, ok, err = copies.findCopy(ctx, "h1", fetch.MediaVideo)
	if err != nil || !ok || found.Name != "h1.video.mp4" || found.Size != 3 {
		t.Errorf("findCopy(match) = %+v, %v, %v", found, ok, err)
	}
	if err := hs.Write(ctx, "h1.audio.m4a", []byte("m4a")); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := copies.findCopy(ctx, "h1", fetch.MediaAudio); err != nil || !ok {
		t.Errorf("findCopy(audio) = %v, %v", ok, err)
	}
	names, err := copies.listCopies(ctx, "h1")
	if err != nil || len(names) != 2 {
		t.Errorf("listCopies = %v, %v, want the video and the sound alone", names, err)
	}
}

func TestStoreWriterLimitsAndChunks(t *testing.T) {
	if copyChunk != 1048576 {
		t.Fatalf("copyChunk = %d, want 1048576", copyChunk)
	}
	var chunks [][]byte
	var reports []int64
	w := &storeWriter{
		limit: copyChunk + 5,
		appendChunk: func(chunk []byte) error {
			chunks = append(chunks, bytes.Clone(chunk))
			return nil
		},
		report: func(n int64) {
			reports = append(reports, n)
		},
	}
	if err := w.flush(); err != nil || len(chunks) != 0 {
		t.Fatalf("empty flush = %v, chunks = %d", err, len(chunks))
	}
	block := make([]byte, copyChunk)
	n, err := w.Write(block)
	if err != nil || n != copyChunk || len(chunks) != 1 || len(chunks[0]) != copyChunk || len(reports) != 1 || reports[0] != copyChunk {
		t.Fatalf("Write(copyChunk) = (%d, %v), chunks=%d, reports=%v", n, err, len(chunks), reports)
	}
	n, err = w.Write([]byte("12345"))
	if err != nil || n != 5 {
		t.Fatalf("Write(5) = (%d, %v)", n, err)
	}
	if n, err := w.Write([]byte("6")); !errors.Is(err, ErrTooLarge) || n != 0 {
		t.Fatalf("Write past limit = (%d, %v), want (0, ErrTooLarge)", n, err)
	}
	if err := w.flush(); err != nil || len(chunks) != 2 || string(chunks[1]) != "12345" || reports[1] != copyChunk+5 {
		t.Fatalf("flush = %v, chunks=%d, reports=%v", err, len(chunks), reports)
	}

	boom := errors.New("append failed")
	wErr := &storeWriter{
		limit:       1,
		appendChunk: func([]byte) error { return boom },
		report:      func(int64) {},
	}
	if _, err := wErr.Write([]byte("ab")); !errors.Is(err, ErrTooLarge) {
		t.Errorf("Write(2) with limit 1 = %v, want ErrTooLarge", err)
	}
	if _, err := wErr.Write([]byte("a")); err != nil {
		t.Fatal(err)
	}
	if err := wErr.flush(); !errors.Is(err, boom) {
		t.Errorf("flush with append error = %v, want %v", err, boom)
	}
	wChunkErr := &storeWriter{
		limit:       0,
		appendChunk: func([]byte) error { return boom },
		report:      func(int64) {},
	}
	if _, err := wChunkErr.Write(make([]byte, copyChunk)); !errors.Is(err, boom) {
		t.Errorf("Write(copyChunk) with append error = %v, want %v", err, boom)
	}
}

// hookedLinks is the links over a vault whose reads and writes a test can make fail: the vault, the hooks over its
// vault, store, texts and queue, the fetcher the links use and the largest size of a copy.
type hookedLinks struct {
	links       *testLinks
	vault       *hosttest.Vault
	hookedVault *hookVault
	hookedStore *hookStore
	hookedTexts *hookTexts
	hookedQueue *hookQueue
	fetcher     *stubFetcher
	copyMaxSize *int64
}

func createTestLinks() hookedLinks {
	v := hosttest.New("Mills")
	hv := &hookVault{Vault: v}
	hs := &hookStore{Store: v.Store()}
	texts := hosttest.NewTexts(v.Vault().ID, "plug")
	texts.SetStore("plug", v.Store())
	ht := &hookTexts{Texts: texts, fake: texts}
	hq := &hookQueue{Queue: hosttest.NewQueue()}
	sf := &stubFetcher{
		canCopy:   true,
		meta:      fetch.Metadata{Bytes: 4},
		text:      fetch.Text{Producer: "article", Title: "T", Prose: "body"},
		copyRes:   fetch.Copy{MediaType: "video/mp4", Extension: ".mp4"},
		copyBytes: []byte("data"),
	}
	copyMaxSize := new(int64)
	l := newTestLinks(Host{GetVault: func(id domain.VaultID) Vault {
		// A link names the vault it was made in, so the hooks answer for that vault too.
		if id == "" || id == v.Vault().ID {
			return Vault{Files: hv, Writer: hv}
		}
		other := v.With(id)
		return Vault{Files: other, Writer: other}
	}, Store: func(id domain.VaultID) Folder {
		hs.setWithVault(id)
		return Folder{Files: hs, Writer: hs}
	}, GetTexts: func(id domain.VaultID) Texts {
		ht.setWithVault(id)
		return ht
	}, Queue: hq, Clock: newFakeClock(time.Unix(1_700_000_000, 0)), Entropy: random.Entropy{}},
		func() ports.Fetcher { return sf },
		func() fetch.Settings { return fetch.Settings{CopyMaxSize: *copyMaxSize} })
	return hookedLinks{links: l, vault: v, hookedVault: hv, hookedStore: hs, hookedTexts: ht, hookedQueue: hq, fetcher: sf, copyMaxSize: copyMaxSize}
}

func TestLinksCloseReadAndStoreScoping(t *testing.T) {
	ctx := t.Context()
	hooked := createTestLinks()
	l, v, hv, hs, ht, sf := hooked.links, hooked.vault, hooked.hookedVault, hooked.hookedStore, hooked.hookedTexts, hooked.fetcher

	// Scoping with empty vs non-empty Vault.
	hs.setWithVault("dirty")
	_ = l.MediaCopy.getStore("")
	if got := hs.getWithVault(); got != "" {
		t.Errorf("getStore(empty) asked for the folder of %q", got)
	}
	_ = l.MediaCopy.getStore("v-1")
	if got := hs.getWithVault(); got != "v-1" {
		t.Errorf("getStore(v-1) withVault = %q", got)
	}
	ht.setWithVault("dirty")
	_ = l.TextFetch.getTexts("")
	if got := ht.getWithVault(); got != "" {
		t.Errorf("getTexts(empty) asked for the texts of %q", got)
	}
	_ = l.TextFetch.getTexts("v-1")
	if got := ht.getWithVault(); got != "v-1" {
		t.Errorf("getTexts(v-1) withVault = %q", got)
	}

	// Read edge cases.
	v.WriteFile("notes/note.txt", "---\ntype: link\nurl: https://example.com/\n---\n")
	if _, err := l.Read(ctx, "notes/note.txt"); !errors.Is(err, ErrNotALink) {
		t.Errorf("Read(.txt) = %v, want ErrNotALink", err)
	}
	if _, err := l.Read(ctx, "notes/missing.md"); !errors.Is(err, host.ErrNotExist) {
		t.Errorf("Read(missing.md) = %v, want ErrNotExist", err)
	}
	v.WriteFile("notes/empty-url.md", "---\ntype: link\nurl: \"\"\n---\n")
	if _, err := l.Read(ctx, "notes/empty-url.md"); !errors.Is(err, ErrNotALink) {
		t.Errorf("Read(empty url) = %v, want ErrNotALink", err)
	}
	v.WriteFile("notes/num-url.md", "---\ntype: link\nurl: 42\n---\n")
	if _, err := l.Read(ctx, "notes/num-url.md"); !errors.Is(err, ErrNotALink) {
		t.Errorf("Read(numeric url) = %v, want ErrNotALink", err)
	}
	v.WriteFile("notes/bad-url.md", "---\ntype: link\nurl: ftp://example.com/file\n---\n")
	if _, err := l.Read(ctx, "notes/bad-url.md"); !errors.Is(err, ErrNotALink) || !errors.Is(err, address.ErrNotAURL) {
		t.Errorf("Read(ftp url) = %v, want ErrNotALink and ErrNotAURL", err)
	}

	boom := errors.New("vault error")
	hv.getVaultErr = boom
	v.WriteFile("notes/good.md", "---\ntype: link\nurl: https://example.com/\n---\n")
	if _, err := l.Read(ctx, "notes/good.md"); !errors.Is(err, boom) {
		t.Errorf("Read(getVault error) = %v, want %v", err, boom)
	}
	hv.getVaultErr = nil

	// Close cancels in-flight background work and waits for it.
	started := make(chan struct{})
	canceled := make(chan struct{})
	release := make(chan struct{})
	var waited atomic.Bool
	sf.onText = func(runCtx context.Context) (fetch.Text, error) {
		close(started)
		select {
		case <-runCtx.Done():
			close(canceled)
			<-release
			waited.Store(true)
			return fetch.Text{}, runCtx.Err()
		case <-time.After(500 * time.Millisecond):
			return fetch.Text{}, errors.New("close did not cancel context")
		}
	}
	l.StartFetch(ctx, Link{Path: "notes/good.md", Address: "https://example.com/", Key: "k1"})
	<-started
	closed := make(chan struct{})
	go func() {
		l.Close()
		close(closed)
	}()
	<-canceled
	select {
	case <-closed:
		t.Fatal("Close returned before background fetch finished")
	default:
	}
	close(release)
	<-closed
	if !waited.Load() {
		t.Error("Close returned before background fetch finished")
	}
}

func TestLinksFetchCopyAndDeleteErrorBranches(t *testing.T) {
	ctx := t.Context()
	hooked := createTestLinks()
	l, v, hv, hs, ht, hq, sf, maxSize := hooked.links, hooked.vault, hooked.hookedVault, hooked.hookedStore, hooked.hookedTexts, hooked.hookedQueue, hooked.fetcher, hooked.copyMaxSize
	var reported []string
	l.Background.report = func(what string, _ error) {
		reported = append(reported, what)
	}
	t.Cleanup(l.Close)

	made, err := l.Create(ctx, "", "links", "https://example.com/a")
	if err != nil {
		t.Fatal(err)
	}
	rawNote, _ := v.ReadContent(made.Path)
	ht.fake.WriteFile(made.Path, []byte(rawNote))

	boom := errors.New("store failure")
	hs.writeErr = func(string) error { return boom }
	if _, err := l.Create(ctx, "", "links", "https://www.youtube.com/watch?v=tidalmill01"); !errors.Is(err, boom) {
		t.Errorf("Create(writePage err) = %v, want %v", err, boom)
	}
	hs.writeErr = nil

	hv.scanErr = boom
	if _, err := l.Create(ctx, "", "links", "https://example.com/scan-fail"); !errors.Is(err, boom) {
		t.Errorf("Create(scanErr) = %v, want %v", err, boom)
	}
	hv.scanErr = nil

	// Claim contention on FetchText and Copy.
	l.TextFetch.claims.claim(made)
	if err := l.FetchText(ctx, made); !errors.Is(err, ErrBeingFetched) {
		t.Errorf("FetchText while claimed = %v, want ErrBeingFetched", err)
	}
	l.TextFetch.claims.release(made)

	l.MediaCopy.claims.claim(made)
	if size, err := l.Copy(ctx, made, fetch.MediaVideo); !errors.Is(err, ErrBeingFetched) || size != 0 {
		t.Errorf("Copy while claimed = (%d, %v), want (0, ErrBeingFetched)", size, err)
	}
	l.MediaCopy.claims.release(made)

	// readRecord error paths.
	hs.readErr = func(name string) error {
		if name == made.Key+recordExt {
			return boom
		}
		return nil
	}
	if err := l.FetchText(ctx, made); !errors.Is(err, boom) {
		t.Errorf("FetchText(readRecord err) = %v, want %v", err, boom)
	}
	hs.readErr = nil

	// FetchText when fetcher returns error, and when writeText fails.
	sf.textErr = boom
	if err := l.FetchText(ctx, made); !errors.Is(err, boom) {
		t.Errorf("FetchText(fetcher err) = %v, want %v", err, boom)
	}
	sf.textErr = nil
	hs.writeErr = func(string) error { return boom }
	if err := l.FetchText(ctx, made); !errors.Is(err, boom) {
		t.Errorf("FetchText(writeText err) = %v, want %v", err, boom)
	}
	hs.writeErr = nil

	// Successful FetchText records downloader and reports initial task with 0/0 counts.
	hq.tasks = nil
	if err := l.FetchText(ctx, made); err != nil {
		t.Fatal(err)
	}
	if len(hq.tasks) == 0 || hq.tasks[0].CompletedCount != 0 || hq.tasks[0].TotalCount != 0 {
		t.Errorf("FetchText initial task = %+v", hq.tasks)
	}
	rec, err := (records{store: Folder{Files: hs, Writer: hs}, files: linkjson.Codec{}}).readRecord(ctx, made.Key)
	if err != nil || rec.Downloader != "tool v2" {
		t.Errorf("record Downloader = %q (%v), want %q", rec.Downloader, err, "tool v2")
	}

	// endTask with canceled context still finishes the task using an uncanceled context.
	canceledCtx, cancel := context.WithCancel(ctx)
	cancel()
	hq.finishCtx = nil
	l.endTask(canceledCtx, host.Task{ID: "t1"}, context.Canceled)
	if hq.finishCtx == nil || hq.finishCtx.Err() != nil {
		t.Errorf("endTask finishCtx err = %v, want nil", hq.finishCtx)
	}

	// Copy fails where the folder cannot be listed.
	hs.listErr = func(int) error { return boom }
	if size, err := l.Copy(ctx, made, fetch.MediaVideo); !errors.Is(err, boom) || size != 0 {
		t.Errorf("Copy(list err) = (%d, %v), want (0, %v)", size, err, boom)
	}
	hs.listErr = nil

	// prepareCopy ignores a 0-byte copy file and prepares a fresh task with size 0.
	if err := hs.Write(ctx, made.Key+".video.mp4", nil); err != nil {
		t.Fatal(err)
	}
	if prepTask, prepSize, err := l.prepareCopy(ctx, made, fetch.MediaVideo); err != nil || prepTask == nil || prepSize != 0 {
		t.Errorf("prepareCopy(0-byte file) = (%+v, %d, %v), want non-nil task and 0 size", prepTask, prepSize, err)
	}
	if err := hs.Delete(ctx, made.Key+".video.mp4"); err != nil {
		t.Fatal(err)
	}

	// Copy error and boundary paths.
	sf.canCopy = false
	if l.IsCopyable(made.Address) {
		t.Error("IsCopyable = true when canCopy is false")
	}
	if size, err := l.Copy(ctx, made, fetch.MediaVideo); !errors.Is(err, ErrNotCopyable) || size != 0 {
		t.Errorf("Copy(not copyable) = (%d, %v)", size, err)
	}
	sf.canCopy = true
	if !l.IsCopyable(made.Address) {
		t.Error("IsCopyable = false when canCopy is true")
	}

	sf.metaErr = boom
	if size, err := l.Copy(ctx, made, fetch.MediaVideo); !errors.Is(err, boom) || size != 0 {
		t.Errorf("Copy(metaErr) = (%d, %v)", size, err)
	}
	sf.metaErr = nil

	*maxSize = 3
	sf.meta = fetch.Metadata{Bytes: 4}
	if size, err := l.Copy(ctx, made, fetch.MediaVideo); !errors.Is(err, ErrTooLarge) || size != 4 {
		t.Errorf("Copy(too large meta) = (%d, %v), want (4, ErrTooLarge)", size, err)
	}
	*maxSize = 1
	sf.meta = fetch.Metadata{Bytes: 2}
	if size, err := l.Copy(ctx, made, fetch.MediaVideo); !errors.Is(err, ErrTooLarge) || size != 2 {
		t.Errorf("Copy(meta 2 > limit 1) = (%d, %v), want (2, ErrTooLarge)", size, err)
	}
	*maxSize = 4
	sf.meta = fetch.Metadata{Bytes: 4}

	hq.enqueueErr = boom
	if size, err := l.Copy(ctx, made, fetch.MediaVideo); !errors.Is(err, boom) || size != 0 {
		t.Errorf("Copy(enqueueErr) = (%d, %v)", size, err)
	}
	hq.enqueueErr = nil

	hs.deleteErr = func(name string) error {
		if name == made.Key+partExt {
			return boom
		}
		return nil
	}
	if size, err := l.Copy(ctx, made, fetch.MediaVideo); !errors.Is(err, boom) || size != 0 {
		t.Errorf("Copy(delete part err) = (%d, %v)", size, err)
	}
	hs.deleteErr = nil

	hs.appendErr = func(string) error { return boom }
	if size, err := l.Copy(ctx, made, fetch.MediaVideo); !errors.Is(err, boom) || size != 0 {
		t.Errorf("Copy(flush appendErr) = (%d, %v)", size, err)
	}
	hs.appendErr = nil

	sf.copyRes = fetch.Copy{MediaType: "application/octet-stream", Extension: ".exe"}
	if size, err := l.Copy(ctx, made, fetch.MediaVideo); err == nil || size != 0 {
		t.Errorf("Copy(.exe) = (%d, %v), want (0, error)", size, err)
	}
	sf.copyRes = fetch.Copy{MediaType: "video/mp4", Extension: ".mp4"}

	hs.renameErr = boom
	if size, err := l.Copy(ctx, made, fetch.MediaVideo); !errors.Is(err, boom) || size != 0 {
		t.Errorf("Copy(renameErr) = (%d, %v)", size, err)
	}
	hs.renameErr = nil

	hq.releaseErr = boom
	if _, err := l.Copy(ctx, made, fetch.MediaVideo); !errors.Is(err, boom) {
		t.Errorf("Copy(releaseErr) = %v", err)
	}
	hq.releaseErr = nil
	if err := hs.Delete(ctx, made.Key+".video.mp4"); err != nil {
		t.Fatal(err)
	}

	// setAddress, publishCopy, and deleteUnreferencedCopies when store has no copies.
	if err := setAddress(ctx, l.MediaCopy.getVault(""), Link{Path: "links/missing.md"}, mediaKey, "x"); !errors.Is(err, host.ErrNotExist) {
		t.Errorf("setAddress(missing) = %v, want ErrNotExist", err)
	}
	v.WriteFile("links/unterminated.md", "---\ntype: link\n")
	if err := setAddress(ctx, l.MediaCopy.getVault(""), Link{Path: "links/unterminated.md"}, mediaKey, "x"); err == nil {
		t.Error("setAddress(unterminated frontmatter) succeeded")
	}
	if err := setAddress(ctx, l.MediaCopy.getVault(""), made, mediaKey, ""); err != nil {
		t.Fatal(err)
	}
	hv.writeErr = boom
	if err := setAddress(ctx, l.MediaCopy.getVault(""), made, mediaKey, ""); err != nil {
		t.Errorf("setAddress(unchanged) called Write and returned %v", err)
	}
	if err := setAddress(ctx, l.MediaCopy.getVault(""), made, mediaKey, "plugin://plug/x"); !errors.Is(err, boom) {
		t.Errorf("setAddress(writeErr) = %v, want %v", err, boom)
	}
	if err := l.publishCopy(ctx, made, "x.mp4"); !errors.Is(err, boom) {
		t.Errorf("publishCopy(setAddress err) = %v, want %v", err, boom)
	}
	hv.writeErr = nil

	hv.getPathsErr = boom
	if err := l.deleteUnreferencedCopies(ctx, made); err != nil {
		t.Errorf("deleteUnreferencedCopies(no copies) = %v, want nil", err)
	}
	hv.getPathsErr = nil

	// Copy with 1-byte file at exact maxSize=1, then 2nd Copy reuses existing 1-byte file without downloading.
	*maxSize = 1
	sf.meta = fetch.Metadata{Bytes: 1}
	sf.copyBytes = []byte{0x7f}
	sf.downloads = 0
	hq.tasks = nil
	size, err := l.Copy(ctx, made, fetch.MediaVideo)
	if err != nil || size != 1 || sf.downloads != 1 {
		t.Fatalf("Copy(1 byte) = (%d, %v), downloads=%d", size, err, sf.downloads)
	}
	if len(hq.tasks) < 2 || hq.tasks[0].CompletedCount != 0 || hq.tasks[0].TotalCount != 0 || hq.tasks[1].CompletedCount != 1 || hq.tasks[1].TotalCount != 1 {
		t.Errorf("Copy tasks = %+v", hq.tasks)
	}
	size, err = l.Copy(ctx, made, fetch.MediaVideo)
	if err != nil || size != 1 || sf.downloads != 1 {
		t.Fatalf("second Copy(1 byte) = (%d, %v), downloads=%d", size, err, sf.downloads)
	}

	// DeleteCopy and deleteUnreferencedCopies error branches when a copy is present.
	l.MediaCopy.claims.claim(made)
	if err := l.DeleteCopy(canceledCtx, made); !errors.Is(err, context.Canceled) || l.MediaCopy.claims.claim(made) {
		t.Errorf("DeleteCopy(waitClaim canceled) = %v or released claim", err)
	}
	l.MediaCopy.claims.release(made)

	if err := l.DeleteCopy(ctx, Link{Path: "links/missing.md", Key: made.Key}); !errors.Is(err, host.ErrNotExist) {
		t.Errorf("DeleteCopy(missing note) = %v, want ErrNotExist", err)
	}

	hv.getPathsErr = boom
	if err := l.deleteUnreferencedCopies(ctx, made); !errors.Is(err, boom) {
		t.Errorf("deleteUnreferencedCopies(getPathsErr) = %v, want %v", err, boom)
	}
	hv.getPathsErr = nil

	hv.readErr = func(path string) error {
		if path == made.Path {
			return boom
		}
		return nil
	}
	if _, err := listMediaAddresses(ctx, hv, made); !errors.Is(err, boom) {
		t.Errorf("listMediaAddresses(readErr) = %v, want %v", err, boom)
	}
	hv.readErr = nil

	hs.listErr = func(int) error { return boom }
	if err := l.DeleteCopy(ctx, made); !errors.Is(err, boom) {
		t.Errorf("DeleteCopy(listErr) = %v", err)
	}
	hs.listErr = nil

	hs.deleteErr = func(name string) error {
		if name == made.Key+".video.mp4" {
			return boom
		}
		return nil
	}
	if err := l.DeleteCopy(ctx, made); !errors.Is(err, boom) {
		t.Errorf("DeleteCopy(deleteErr) = %v, want %v", err, boom)
	}
	hs.deleteErr = nil

	if err := l.deleteUnreferencedCopies(ctx, Link{Path: "links/gone.md", Key: made.Key}); err != nil {
		t.Fatalf("deleteUnreferencedCopies(missing link path) = %v", err)
	}
	if _, err := hs.Read(ctx, made.Key+".video.mp4"); !errors.Is(err, host.ErrNotExist) {
		t.Errorf("the copy no note refers to is kept: %v", err)
	}

	// StartFetch copies video when IsCopyable is true, and reportBackgroundError filters non-actionable errors.
	sf.downloads = 0
	l.StartFetch(ctx, made)
	l.wg.Wait()
	if sf.downloads != 1 {
		t.Errorf("StartFetch downloads = %d, want 1", sf.downloads)
	}

	reported = nil
	l.reportBackgroundError(ctx, "fetch the text of", made, nil)
	l.reportBackgroundError(canceledCtx, "fetch the text of", made, boom)
	l.reportBackgroundError(ctx, "fetch the text of", made, ErrBeingFetched)
	if len(reported) != 0 {
		t.Errorf("reportBackgroundError reported %v on ignored errors", reported)
	}
	l.reportBackgroundError(ctx, "fetch the text of", made, boom)
	if len(reported) != 1 || reported[0] != "fetch the text of "+made.Path {
		t.Errorf("reportBackgroundError = %v, want [fetch the text of %s]", reported, made.Path)
	}
}

func newFakeClock(start time.Time) *clocktest.Fake {
	source := new(clocktest.Fake)
	source.Set(start)
	return source
}

// testLinks is the use cases of the package over one host, built as the service builds them.
type testLinks struct {
	*Background
	*Notes
	*TextFetch
	*MediaCopy
	*MissingTexts
	*Importer
}

func newTestLinks(h Host, fetcher func() ports.Fetcher, settings func() fetch.Settings) *testLinks {
	work := NewBackground(h)
	notes := NewNotes(h, work, fetcher, playerpage.Renderer{})
	texts := NewTextFetch(h, work, fetcher, settings, linkjson.Codec{})
	copies := NewMediaCopy(h, work, fetcher, settings)
	return &testLinks{
		Background: work, Notes: notes, TextFetch: texts, MediaCopy: copies,
		MissingTexts: NewMissingTexts(h, work, texts, settings), Importer: NewImporter(work, notes, texts, copies),
	}
}
