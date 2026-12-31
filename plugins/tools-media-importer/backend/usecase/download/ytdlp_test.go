package download

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"path"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock/clocktest"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/fetch"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/internal/adapter/ytdlpjson"
)

type fakeFiles struct {
	files        map[string][]byte
	dirs         map[string][]string
	writeTempErr error
	readDirErr   error
	copyFileErr  error
	deleteErr    error
	withDirErr   error
	nextTemp     rune
}

func newFakeFiles() *fakeFiles {
	return &fakeFiles{
		files: map[string][]byte{},
		dirs:  map[string][]string{},
	}
}

func (f *fakeFiles) WriteTemp(pattern string, content []byte) (string, error) {
	if f.writeTempErr != nil {
		return "", f.writeTempErr
	}
	f.nextTemp++
	name := path.Join("/tmp", strings.ReplaceAll(pattern, "*", string('a'+f.nextTemp)))
	f.files[name] = append([]byte(nil), content...)
	return name, nil
}

func (f *fakeFiles) ReadDir(dir string) ([]FileEntry, error) {
	if f.readDirErr != nil {
		return nil, f.readDirErr
	}
	entries := make([]FileEntry, 0, len(f.dirs[dir]))
	for _, name := range f.dirs[dir] {
		entries = append(entries, FileEntry{Name: name, Size: int64(len(f.files[path.Join(dir, name)]))})
	}
	return entries, nil
}

func (f *fakeFiles) CopyFile(p string, into io.Writer) error {
	if f.copyFileErr != nil {
		return f.copyFileErr
	}
	data, ok := f.files[p]
	if !ok {
		return errors.New("not found: " + p)
	}
	_, err := into.Write(data)
	return err
}

func (f *fakeFiles) Delete(p string) error {
	if f.deleteErr != nil {
		return f.deleteErr
	}
	delete(f.files, p)
	return nil
}

func (f *fakeFiles) WithTempDir(pattern string, fn func(dir string) error) error {
	if f.withDirErr != nil {
		return f.withDirErr
	}
	return fn("/tmp/" + pattern + "1")
}

type fakePaths struct{}

func (fakePaths) Join(dir, name string) string { return path.Join(dir, name) }

type scriptRunner struct {
	runFn       func(ctx context.Context, command, env []string, into io.Writer, args ...string) ([]byte, string, error)
	lookPathFn  func(file string) (string, error)
	reportedErr []string
	calls       [][]string
}

func (r *scriptRunner) LookPath(file string) (string, error) {
	if r.lookPathFn != nil {
		return r.lookPathFn(file)
	}
	return "", errors.New("not found")
}

func (r *scriptRunner) Environ() []string { return nil }

func (r *scriptRunner) Run(ctx context.Context, command, env []string, into io.Writer, args ...string) ([]byte, string, error) {
	r.calls = append(r.calls, append([]string(nil), args...))
	if r.runFn != nil {
		return r.runFn(ctx, command, env, into, args...)
	}
	return nil, "", nil
}

func (r *scriptRunner) ReportError(what string, _ error) {
	r.reportedErr = append(r.reportedErr, what)
}

func TestDownloaderNewOpenCanHandleAndModel(t *testing.T) {
	runner := &scriptRunner{
		lookPathFn: func(file string) (string, error) {
			if file == "yt-dlp" {
				return "/usr/bin/yt-dlp", nil
			}
			return "", errors.New("missing")
		},
		runFn: func(context.Context, []string, []string, io.Writer, ...string) ([]byte, string, error) {
			return []byte("2026.01.01\n"), "", nil
		},
	}
	web := fakeWeb{page: "<html><head><title>Article Title</title></head><body><article><p>Body text.</p></article></body></html>"}

	dl := Open(Tools{Runner: runner, Files: newFakeFiles(), Paths: fakePaths{}, Web: web, Output: ytdlpjson.Output{}}, fetch.NewDefaultConfig())
	if !dl.CanHandle("https://youtu.be/abc") || !dl.CanHandle("https://example.com/post") {
		t.Fatal("real downloader should handle both video and web pages")
	}
	if got := dl.GetDownloadModel(t.Context(), "https://youtu.be/abc"); got.Tool != "yt-dlp" || got.Version != "2026.01.01" {
		t.Errorf("video model = %+v, want yt-dlp 2026.01.01", got)
	}
	if got := dl.GetDownloadModel(t.Context(), "https://example.com/post"); got.Tool != "go-readability" || got.Producer != "article" {
		t.Errorf("page model = %+v, want go-readability/article", got)
	}

	empty := &Downloader{}
	if empty.CanHandle("https://example.com") {
		t.Error("empty downloader should not handle any URL")
	}
	if got := empty.GetDownloadModel(t.Context(), "https://example.com"); got != (fetch.Model{}) {
		t.Errorf("empty model = %+v, want zero Model", got)
	}
}

func TestProgramGetPath(t *testing.T) {
	if got := (program{}).getPath(); got != "" {
		t.Errorf("empty program.getPath() = %q, want empty", got)
	}
	if got := (program{command: []string{"/usr/bin/ffmpeg"}}).getPath(); got != "/usr/bin/ffmpeg" {
		t.Errorf("single program.getPath() = %q, want /usr/bin/ffmpeg", got)
	}
	if got := (program{command: []string{"/usr/bin/ffmpeg", "-v"}}).getPath(); got != "" {
		t.Errorf("multi-arg program.getPath() = %q, want empty", got)
	}
}

func TestPageProviderGetMetadata(t *testing.T) {
	validHTML := "<html><head><title>Page Meta</title></head><body><article><p>Readability body text here.</p></article></body></html>"
	pages := NewPages(fakeWeb{page: validHTML})
	meta, err := pages.GetMetadata(t.Context(), "https://example.com/post")
	if err != nil {
		t.Fatalf("GetMetadata: %v", err)
	}
	if meta.Title != "Page Meta" || meta.Bytes != 0 || meta.Length != 0 {
		t.Errorf("meta = %+v, want the title alone", meta)
	}

	fetchErr := errors.New("network down")
	if got, err := NewPages(fakeWeb{err: fetchErr}).GetMetadata(t.Context(), "https://example.com/post"); !errors.Is(err, fetchErr) || got.Bytes != 0 || got.Length != 0 {
		t.Errorf("GetMetadata(err) = %v, want %v", err, fetchErr)
	}
}

func TestYtDLPCanHandleAndVersionFallback(t *testing.T) {
	absentRunner := &scriptRunner{}
	absent := newTestYtDLP(fetch.NewDefaultConfig(), absentRunner, newFakeFiles(), fakePaths{})
	if absent.CanHandle("https://youtu.be/abc") || absent.copy.CanHandle("https://youtu.be/abc") {
		t.Error("absent yt-dlp should not handle video URL")
	}
	if got := absent.GetDownloadModel(t.Context(), "https://youtu.be/abc").Version; got != "" {
		t.Errorf("absent yt-dlp version = %q, want empty", got)
	}
	if len(absentRunner.calls) != 0 {
		t.Errorf("the missing program was called with %v", absentRunner.calls)
	}

	failing := newTestYtDLP(
		fetch.Config{Video: fetch.Tool{Command: []string{"/bin/yt-dlp"}}},
		&scriptRunner{runFn: func(context.Context, []string, []string, io.Writer, ...string) ([]byte, string, error) {
			return nil, "boom", errors.New("exit 1")
		}},
		newFakeFiles(),
		fakePaths{},
	)
	if !failing.CanHandle("https://youtu.be/abc") || failing.CanHandle("https://example.com/post") ||
		!failing.copy.CanHandle("https://youtu.be/abc") || failing.copy.CanHandle("https://example.com/post") {
		t.Error("present yt-dlp CanHandle misclassified URL")
	}
	if got := failing.GetDownloadModel(t.Context(), "https://youtu.be/abc").Version; got != "" {
		t.Errorf("failing yt-dlp version = %q, want empty", got)
	}
}

func TestVersionProbeCachesOnlySuccessfulResults(t *testing.T) {
	calls := 0
	getVersion := keepVersion(func(ctx context.Context) string {
		calls++
		if ctx.Err() != nil {
			return ""
		}
		return "2026.12.01"
	})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got := getVersion(ctx); got != "" {
		t.Errorf("canceled probe = %q, want no version", got)
	}
	for range 2 {
		if got := getVersion(t.Context()); got != "2026.12.01" {
			t.Errorf("version = %q", got)
		}
	}
	if calls != 2 {
		t.Errorf("the version was read %d times, want one canceled and one completed probe", calls)
	}
}

func TestYtDLPMetadataCachingAndErrors(t *testing.T) {
	ctx := t.Context()
	infoJSON := []byte(`{"title":"Tidal Mill","language":"en","duration":3.5,"filesize":4096,"subtitles":{"en":[{}]}}`)
	files := newFakeFiles()
	runner := &scriptRunner{
		runFn: func(context.Context, []string, []string, io.Writer, ...string) ([]byte, string, error) {
			return infoJSON, "", nil
		},
	}
	y := newTestYtDLP(fetch.Config{Video: fetch.Tool{Command: []string{"/bin/yt-dlp"}}}, runner, files, fakePaths{})

	meta, err := y.GetMetadata(ctx, "https://youtu.be/abc")
	if err != nil {
		t.Fatalf("GetMetadata: %v", err)
	}
	if meta.Title != "Tidal Mill" || meta.Length != 3500 || meta.Bytes != 4096 {
		t.Errorf("meta = %+v", meta)
	}
	if len(runner.calls) != 1 {
		t.Fatalf("calls = %d, want 1", len(runner.calls))
	}

	// Second call hits cache without invoking runner.
	if _, err := y.GetMetadata(ctx, "https://youtu.be/abc"); err != nil {
		t.Fatalf("GetMetadata(cached): %v", err)
	}
	if len(runner.calls) != 1 {
		t.Errorf("cached call invoked runner: calls = %d", len(runner.calls))
	}
	target := y.getTarget("https://youtu.be/abc")
	if len(target) != 2 || target[0] != "--load-info-json" {
		t.Errorf("getTarget(cached) = %v, want [--load-info-json <path>]", target)
	}

	// Missing cached file falls back to raw URL and re-probes.
	clear(files.files)
	if got := y.getTarget("https://youtu.be/abc"); !slices.Equal(got, []string{"https://youtu.be/abc"}) {
		t.Errorf("getTarget(evicted) = %v", got)
	}
	files.writeTempErr = errors.New("disk full")
	if _, err := y.GetMetadata(ctx, "https://youtu.be/abc"); err != nil {
		t.Fatalf("GetMetadata(writeTempErr): %v", err)
	}
	if len(runner.calls) != 2 || len(runner.reportedErr) != 1 {
		t.Errorf("calls=%d reportedErr=%v, want 2 calls and 1 reported error", len(runner.calls), runner.reportedErr)
	}

	// Parse error on invalid JSON.
	badRunner := &scriptRunner{
		runFn: func(context.Context, []string, []string, io.Writer, ...string) ([]byte, string, error) {
			return []byte("{bad"), "", nil
		},
	}
	yBad := newTestYtDLP(fetch.Config{Video: fetch.Tool{Command: []string{"/bin/yt-dlp"}}}, badRunner, newFakeFiles(), fakePaths{})
	if _, err := yBad.GetMetadata(ctx, "https://youtu.be/bad"); !errors.As(err, new(*json.SyntaxError)) {
		t.Errorf("GetMetadata(bad JSON) = %v, want the JSON error", err)
	}

	// Runner error propagates.
	errRunner := &scriptRunner{
		runFn: func(context.Context, []string, []string, io.Writer, ...string) ([]byte, string, error) {
			return nil, "network error", errors.New("exit 1")
		},
	}
	yErr := newTestYtDLP(fetch.Config{Video: fetch.Tool{Command: []string{"/bin/yt-dlp"}}}, errRunner, newFakeFiles(), fakePaths{})
	if _, err := yErr.GetMetadata(ctx, "https://youtu.be/err"); err == nil || !strings.Contains(err.Error(), "network error") {
		t.Errorf("GetMetadata(runner error) = %v, want the network error", err)
	}
}

func TestYtDLPGetTextAndSubtitles(t *testing.T) {
	ctx := t.Context()
	infoJSON := []byte(`{"title":"Mill","language":"en","duration":2,"subtitles":{"en":[{}]}}`)
	cuesJSON := []byte(`{"events":[{"tStartMs":0,"dDurationMs":1000,"segs":[{"utf8":"Hello world"}]}]}`)

	files := newFakeFiles()
	files.dirs["/tmp/numen-words-1"] = []string{"other.en.json3", "words.en.vtt", "words.en.json3"}
	files.files["/tmp/numen-words-1/words.en.json3"] = cuesJSON

	runner := &scriptRunner{
		runFn: func(_ context.Context, _, _ []string, _ io.Writer, args ...string) ([]byte, string, error) {
			if slices.Contains(args, "--dump-single-json") {
				return infoJSON, "", nil
			}
			return nil, "", nil
		},
	}
	y := newTestYtDLP(fetch.Config{Video: fetch.Tool{Command: []string{"/bin/yt-dlp"}}}, runner, files, fakePaths{})

	text, err := y.GetText(ctx, "https://youtu.be/abc", fetch.PreferredCaptions{Languages: []string{"en"}})
	if err != nil {
		t.Fatalf("GetText: %v", err)
	}
	if text.Title != "Mill" || text.Producer != "captions" || len(text.Cues) != 1 || text.Cues[0].Text != "Hello world" {
		t.Errorf("GetText = %+v", text)
	}

	// No captions available -> ErrNothingDownloaded.
	noCapRunner := &scriptRunner{
		runFn: func(context.Context, []string, []string, io.Writer, ...string) ([]byte, string, error) {
			return []byte(`{"title":"Silent"}`), "", nil
		},
	}
	yNoCap := newTestYtDLP(fetch.Config{Video: fetch.Tool{Command: []string{"/bin/yt-dlp"}}}, noCapRunner, newFakeFiles(), fakePaths{})
	if _, err := yNoCap.GetText(ctx, "https://youtu.be/silent", fetch.PreferredCaptions{}); !errors.Is(err, fetch.ErrNothingDownloaded) {
		t.Errorf("GetText(no captions) = %v, want ErrNothingDownloaded", err)
	}

	// GetMetadata error propagates.
	failMeta := newTestYtDLP(fetch.Config{Video: fetch.Tool{Command: []string{"/bin/yt-dlp"}}}, &scriptRunner{
		runFn: func(context.Context, []string, []string, io.Writer, ...string) ([]byte, string, error) {
			return nil, "boom", errors.New("exit 1")
		},
	}, newFakeFiles(), fakePaths{})
	if _, err := failMeta.GetText(ctx, "https://youtu.be/fail", fetch.PreferredCaptions{}); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Errorf("GetText(meta error) = %v, want the probe failure", err)
	}

	// fetchSubtitles error branches.
	subFailRunner := &scriptRunner{
		runFn: func(context.Context, []string, []string, io.Writer, ...string) ([]byte, string, error) {
			return nil, "sub err", errors.New("exit 1")
		},
	}
	ySubFail := newTestYtDLP(fetch.Config{Video: fetch.Tool{Command: []string{"/bin/yt-dlp"}}}, subFailRunner, newFakeFiles(), fakePaths{})
	if _, err := ySubFail.fetchSubtitles(ctx, "https://youtu.be/abc", "en"); err == nil || !strings.Contains(err.Error(), "sub err") {
		t.Errorf("fetchSubtitles(run error) = %v, want the subtitle command failure", err)
	}
	if _, err := ySubFail.fetchSubtitles(ctx, "https://youtu.be/abc", ""); !errors.Is(err, fetch.ErrNothingDownloaded) || len(subFailRunner.calls) != 1 {
		t.Errorf("fetchSubtitles without language = %v, calls = %v", err, subFailRunner.calls)
	}

	filesReadDirErr := newFakeFiles()
	filesReadDirErr.readDirErr = errors.New("readdir failed")
	yReadDir := newTestYtDLP(fetch.Config{Video: fetch.Tool{Command: []string{"/bin/yt-dlp"}}}, &scriptRunner{}, filesReadDirErr, fakePaths{})
	if _, err := yReadDir.fetchSubtitles(ctx, "https://youtu.be/abc", "en"); !errors.Is(err, fetch.ErrNothingDownloaded) {
		t.Errorf("fetchSubtitles(readDirErr) = %v, want ErrNothingDownloaded", err)
	}

	filesNoWords := newFakeFiles()
	filesNoWords.dirs["/tmp/numen-words-1"] = []string{"unrelated.vtt"}
	yNoWords := newTestYtDLP(fetch.Config{Video: fetch.Tool{Command: []string{"/bin/yt-dlp"}}}, &scriptRunner{}, filesNoWords, fakePaths{})
	if _, err := yNoWords.fetchSubtitles(ctx, "https://youtu.be/abc", "en"); !errors.Is(err, fetch.ErrNothingDownloaded) {
		t.Errorf("fetchSubtitles(no words file) = %v, want ErrNothingDownloaded", err)
	}

	filesBadJSON := newFakeFiles()
	filesBadJSON.dirs["/tmp/numen-words-1"] = []string{"words.en.json3"}
	filesBadJSON.files["/tmp/numen-words-1/words.en.json3"] = []byte("{bad")
	yBadJSON := newTestYtDLP(fetch.Config{Video: fetch.Tool{Command: []string{"/bin/yt-dlp"}}}, &scriptRunner{}, filesBadJSON, fakePaths{})
	if _, err := yBadJSON.fetchSubtitles(ctx, "https://youtu.be/abc", "en"); !errors.As(err, new(*json.SyntaxError)) {
		t.Errorf("fetchSubtitles(bad JSON) = %v, want the JSON error", err)
	}

	filesEmptyCues := newFakeFiles()
	filesEmptyCues.dirs["/tmp/numen-words-1"] = []string{"words.en.json3"}
	filesEmptyCues.files["/tmp/numen-words-1/words.en.json3"] = []byte(`{"events":[]}`)
	yEmptyCues := newTestYtDLP(fetch.Config{Video: fetch.Tool{Command: []string{"/bin/yt-dlp"}}}, &scriptRunner{}, filesEmptyCues, fakePaths{})
	if _, err := yEmptyCues.fetchSubtitles(ctx, "https://youtu.be/abc", "en"); !errors.Is(err, fetch.ErrNothingDownloaded) {
		t.Errorf("fetchSubtitles(empty cues) = %v, want ErrNothingDownloaded", err)
	}
}

func TestSubtitlesReturnTheFileReadError(t *testing.T) {
	files := newFakeFiles()
	files.dirs["/tmp/numen-words-1"] = []string{"words.en.json3"}
	files.copyFileErr = errors.New("cannot read the captions")
	y := newTestYtDLP(fetch.Config{Video: fetch.Tool{Command: []string{"/bin/yt-dlp"}}}, &scriptRunner{}, files, fakePaths{})
	if _, err := y.fetchSubtitles(t.Context(), "https://youtu.be/abc", "en"); !errors.Is(err, files.copyFileErr) {
		t.Errorf("fetchSubtitles = %v, want the file read error", err)
	}
}

func TestDownloadKeepsTheExitErrorAndTheCommandOutput(t *testing.T) {
	failure := errors.New("exit 1")
	for _, c := range []struct {
		err    error
		cancel bool
		want   error
	}{
		{nil, false, nil},
		{failure, false, failure},
		{failure, true, context.Canceled},
	} {
		ctx, cancel := context.WithCancel(t.Context())
		if c.cancel {
			cancel()
		}
		runner := &scriptRunner{runFn: func(context.Context, []string, []string, io.Writer, ...string) ([]byte, string, error) {
			return nil, "a line of output", c.err
		}}
		y := newTestYtDLP(fetch.Config{Video: fetch.Tool{Command: []string{"/bin/yt-dlp"}}}, runner, newFakeFiles(), fakePaths{})
		output, err := y.copy.runDownload(ctx, "copy", nil)
		cancel()
		if output != "a line of output" || !errors.Is(err, c.want) {
			t.Errorf("runDownload = %q, %v, want the output and %v", output, err, c.want)
		}
	}
}

type blockedSizeRead struct {
	*fakeFiles
	started chan struct{}
	release chan struct{}
}

func (f blockedSizeRead) ReadDir(string) ([]FileEntry, error) {
	close(f.started)
	<-f.release
	return nil, nil
}

func TestDownloadWaitsForTheLastSizeRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		files := blockedSizeRead{fakeFiles: newFakeFiles(), started: make(chan struct{}), release: make(chan struct{})}
		runner := &scriptRunner{runFn: func(context.Context, []string, []string, io.Writer, ...string) ([]byte, string, error) {
			<-files.started
			return nil, "", nil
		}}
		y := newTestYtDLP(fetch.Config{Video: fetch.Tool{Command: []string{"/bin/yt-dlp"}}, CopyMaxSize: 1}, runner, files, fakePaths{})
		y.copy.sizeCheckInterval = time.Millisecond
		if args := y.copy.getDownloadArguments("copy", millVideo, fetch.MediaVideo); !slices.Contains(args, "--max-filesize") || !slices.Contains(args, "1") {
			t.Errorf("download arguments = %v, want a one-byte limit", args)
		}
		result := make(chan error, 1)
		go func() {
			_, err := y.copy.runDownload(t.Context(), "copy", nil)
			result <- err
		}()
		<-files.started
		synctest.Wait()
		if len(result) != 0 {
			t.Error("the download ended while its size was still being read")
		}
		close(files.release)
		if err := <-result; err != nil {
			t.Fatal(err)
		}
	})
}

func TestLargestFileSizeReturnsTheDirectoryError(t *testing.T) {
	files := newFakeFiles()
	files.readDirErr = errors.New("cannot read the download folder")
	video := &videoCopy{files: files}
	if _, err := video.getLargestFileSize("copy"); !errors.Is(err, files.readDirErr) {
		t.Errorf("getLargestFileSize = %v, want the directory error", err)
	}
}

type partialDirectory struct{ *fakeFiles }

func (partialDirectory) ReadDir(string) ([]FileEntry, error) {
	return []FileEntry{{Name: "copy.part", Size: 2}}, errors.New("incomplete directory listing")
}

func TestSizeCheckIgnoresAnIncompleteDirectoryListing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		source := new(clocktest.Fake)
		video := &videoCopy{files: partialDirectory{newFakeFiles()}, clock: source, maxSize: 1, sizeCheckInterval: time.Second}
		ctx, stop := context.WithCancelCause(t.Context())
		defer stop(nil)
		go video.watchFileSize(ctx, "copy", stop)
		synctest.Wait()
		source.Advance(time.Second)
		synctest.Wait()
		if cause := context.Cause(ctx); cause != nil {
			t.Errorf("size check stopped the download with %v", cause)
		}
	})
}

func TestYtDLPDownload(t *testing.T) {
	ctx := t.Context()
	files := newFakeFiles()
	files.dirs["/tmp/numen-copy-1"] = []string{"copy.mp4"}
	files.files["/tmp/numen-copy-1/copy.mp4"] = []byte("mp4-bytes")

	runner := &scriptRunner{}
	y := newTestYtDLP(
		fetch.Config{
			Video: fetch.Tool{Command: []string{"/bin/yt-dlp"}},
			Sound: fetch.Tool{Command: []string{"/bin/ffmpeg"}},
		},
		runner, files, fakePaths{},
	)
	var out bytes.Buffer
	got, err := y.Download(ctx, "https://youtu.be/abc", fetch.MediaVideo, &out)
	if err != nil {
		t.Fatalf("Download: %v", err)
	}
	if got.MediaType != "video/mp4" || got.Extension != ".mp4" || out.String() != "mp4-bytes" {
		t.Errorf("Download = %+v, body = %q", got, out.String())
	}
	if len(runner.calls) != 1 || len(runner.calls[0]) < 2 || runner.calls[0][0] != "--ffmpeg-location" || runner.calls[0][1] != "/bin/ffmpeg" {
		t.Errorf("Download args = %v, want leading --ffmpeg-location /bin/ffmpeg", runner.calls)
	}

	// Runner error with active context.
	yRunErr := newTestYtDLP(fetch.Config{Video: fetch.Tool{Command: []string{"/bin/yt-dlp"}}}, &scriptRunner{
		runFn: func(context.Context, []string, []string, io.Writer, ...string) ([]byte, string, error) {
			return nil, "fatal line", errors.New("exit 1")
		},
	}, files, fakePaths{})
	if _, err := yRunErr.Download(ctx, "https://youtu.be/abc", fetch.MediaAudio, io.Discard); err == nil || !strings.Contains(err.Error(), "fatal line") {
		t.Errorf("Download(run error) = %v, want fatal line", err)
	}

	// Runner error with canceled context.
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := yRunErr.Download(canceled, "https://youtu.be/abc", fetch.MediaAudio, io.Discard); !errors.Is(err, context.Canceled) {
		t.Errorf("Download(canceled) = %v, want context.Canceled", err)
	}

	// ReadDir error.
	filesReadDirErr := newFakeFiles()
	filesReadDirErr.readDirErr = errors.New("readdir boom")
	yReadDir := newTestYtDLP(fetch.Config{Video: fetch.Tool{Command: []string{"/bin/yt-dlp"}}}, &scriptRunner{}, filesReadDirErr, fakePaths{})
	if _, err := yReadDir.Download(ctx, "https://youtu.be/abc", fetch.MediaVideo, io.Discard); !errors.Is(err, filesReadDirErr.readDirErr) {
		t.Errorf("Download(readDirErr) = %v, want the directory error", err)
	}

	// Wrong number of output files -> ErrNothingDownloaded.
	filesEmptyDir := newFakeFiles()
	yEmptyDir := newTestYtDLP(fetch.Config{Video: fetch.Tool{Command: []string{"/bin/yt-dlp"}}}, &scriptRunner{}, filesEmptyDir, fakePaths{})
	if _, err := yEmptyDir.Download(ctx, "https://youtu.be/abc", fetch.MediaVideo, io.Discard); !errors.Is(err, fetch.ErrNothingDownloaded) {
		t.Errorf("Download(empty dir) = %v, want ErrNothingDownloaded", err)
	}

	// CopyFile error.
	filesCopyErr := newFakeFiles()
	filesCopyErr.dirs["/tmp/numen-copy-1"] = []string{"copy.mp4"}
	filesCopyErr.copyFileErr = errors.New("copy boom")
	yCopyErr := newTestYtDLP(fetch.Config{Video: fetch.Tool{Command: []string{"/bin/yt-dlp"}}}, &scriptRunner{}, filesCopyErr, fakePaths{})
	if _, err := yCopyErr.Download(ctx, "https://youtu.be/abc", fetch.MediaVideo, io.Discard); err == nil {
		t.Error("Download(copyFileErr) returned nil error")
	}
}

func TestGetMediaType(t *testing.T) {
	cases := map[string]string{
		"a.aac":  "audio/aac",
		"a.aif":  "audio/aiff",
		"a.aiff": "audio/aiff",
		"a.alac": "audio/alac",
		"a.flac": "audio/flac",
		"a.m4a":  "audio/mp4",
		"a.m4b":  "audio/mp4",
		"a.m4p":  "audio/mp4",
		"a.mp3":  "audio/mpeg",
		"a.oga":  "audio/ogg",
		"a.ogg":  "audio/ogg",
		"a.opus": "audio/opus",
		"a.wav":  "audio/wav",
		"a.weba": "audio/webm",
		"v.MP4":  "video/mp4",
		"v.webm": "video/webm",
		"x.bin":  "application/octet-stream",
	}
	for name, want := range cases {
		if got := getMediaType(name); got != want {
			t.Errorf("getMediaType(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestChooseLanguage(t *testing.T) {
	cases := []struct {
		name      string
		meta      fetch.Metadata
		languages []string
		automatic bool
		want      string
	}{
		{
			name:      "manual captions take priority over automatic captions",
			meta:      fetch.Metadata{Captions: []string{"fr"}, IsAutomatic: []string{"en"}},
			languages: []string{"en"},
			automatic: true,
			want:      "fr",
		},
		{
			name:      "the first preferred track precedes a later match",
			meta:      fetch.Metadata{Captions: []string{"en", "fr"}},
			languages: []string{"en", "fr"},
			want:      "en",
		},
		{
			name: "the first original track precedes a later match",
			meta: fetch.Metadata{Captions: []string{"ja-orig", "fr-orig"}},
			want: "ja-orig",
		},
		{
			name:      "matches preferred manual caption",
			meta:      fetch.Metadata{Language: "de", Captions: []string{"de", "en"}},
			languages: []string{"fr", "en"},
			want:      "en",
		},
		{
			name:      "matches -orig variant of preferred language",
			meta:      fetch.Metadata{Captions: []string{"es-orig", "en-orig"}},
			languages: []string{"en"},
			want:      "en-orig",
		},
		{
			name:      "falls back to video language",
			meta:      fetch.Metadata{Language: "de", Captions: []string{"fr", "de"}},
			languages: []string{"en"},
			want:      "de",
		},
		{
			name: "falls back to original track",
			meta: fetch.Metadata{Captions: []string{"fr", "ja-orig"}},
			want: "ja-orig",
		},
		{
			name: "falls back to first track",
			meta: fetch.Metadata{Captions: []string{"fr", "de"}},
			want: "fr",
		},
		{
			name:      "uses automatic captions when allowed and manual absent",
			meta:      fetch.Metadata{IsAutomatic: []string{"en"}},
			languages: []string{"en"},
			automatic: true,
			want:      "en",
		},
		{
			name:      "skips automatic captions when disallowed",
			meta:      fetch.Metadata{IsAutomatic: []string{"en"}},
			languages: []string{"en"},
			automatic: false,
			want:      "",
		},
		{
			name:      "empty when no captions exist",
			meta:      fetch.Metadata{},
			automatic: true,
			want:      "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := chooseLanguage(tc.meta, tc.languages, tc.automatic); got != tc.want {
				t.Errorf("chooseLanguage = %q, want %q", got, tc.want)
			}
		})
	}
}

const millVideo = "https://youtu.be/tidal-mill"

func newMillVideoFetcher(t *testing.T) (testYtDLP, *scriptRunner, *clocktest.Fake) {
	t.Helper()
	files := newFakeFiles()
	files.dirs["/tmp/numen-copy-1"] = []string{"copy.mp4"}
	files.files["/tmp/numen-copy-1/copy.mp4"] = []byte("mp4-bytes")
	runner := &scriptRunner{
		runFn: func(_ context.Context, _, _ []string, _ io.Writer, args ...string) ([]byte, string, error) {
			if slices.Contains(args, "--dump-single-json") {
				return []byte(`{"title":"Tidal Mill","language":"en","duration":3.5}`), "", nil
			}
			return nil, "", nil
		},
	}
	source := new(clocktest.Fake)
	source.Set(time.Date(2026, time.December, 4, 9, 0, 0, 0, time.UTC))
	y := newTestYtDLP(fetch.Config{Video: fetch.Tool{Command: []string{"/bin/yt-dlp"}}}, runner, files, fakePaths{})
	y.setClock(source)
	if _, err := y.GetMetadata(t.Context(), millVideo); err != nil {
		t.Fatalf("GetMetadata: %v", err)
	}
	return y, runner, source
}

func countInfoProbes(calls [][]string) int {
	count := 0
	for _, call := range calls {
		if slices.Contains(call, "--dump-single-json") {
			count++
		}
	}
	return count
}

func TestDownloadReadsTheInfoAgainAfterItExpires(t *testing.T) {
	y, runner, source := newMillVideoFetcher(t)
	source.Advance(6 * time.Hour)

	if _, err := y.Download(t.Context(), millVideo, fetch.MediaVideo, io.Discard); err != nil {
		t.Fatalf("Download: %v", err)
	}

	download := runner.calls[len(runner.calls)-1]
	if slices.Contains(download, "--load-info-json") || !slices.Contains(download, millVideo) {
		t.Errorf("download six hours after the info was read ran yt-dlp with %v, want the address %s instead of the saved info, whose format URLs have expired", download, millVideo)
	}
}

func TestDownloadUsesTheSavedInfoWithinItsLifetime(t *testing.T) {
	y, runner, source := newMillVideoFetcher(t)
	source.Advance(time.Minute)

	if _, err := y.Download(t.Context(), millVideo, fetch.MediaVideo, io.Discard); err != nil {
		t.Fatalf("Download: %v", err)
	}

	download := runner.calls[len(runner.calls)-1]
	if !slices.Contains(download, "--load-info-json") || slices.Contains(download, millVideo) {
		t.Errorf("download a minute after the info was read ran yt-dlp with %v, want --load-info-json with the saved info", download)
	}
	if probes := countInfoProbes(runner.calls); probes != 1 {
		t.Errorf("yt-dlp read the info %d times, want 1", probes)
	}
}

func TestReadingTheInfoAgainDeletesTheExpiredInfoFile(t *testing.T) {
	y, _, source := newMillVideoFetcher(t)
	source.Advance(6 * time.Hour)

	if _, err := y.GetMetadata(t.Context(), millVideo); err != nil {
		t.Fatalf("GetMetadata: %v", err)
	}

	files, ok := y.files.(*fakeFiles)
	if !ok {
		t.Fatalf("the fetcher keeps files in %T", y.files)
	}
	var kept []string
	for name := range files.files {
		if strings.HasPrefix(path.Base(name), "numen-info-") {
			kept = append(kept, name)
		}
	}
	if len(kept) != 1 {
		t.Errorf("the temporary folder keeps the info files %v, want only the one read last", kept)
	}
}

type growingFiles struct {
	*fakeFiles
	size atomic.Int64
}

func (f *growingFiles) ReadDir(string) ([]FileEntry, error) {
	return []FileEntry{{Name: "copy.mp4.part", Size: f.size.Load()}}, nil
}

func TestDownloadStopsACopyThatGrowsPastTheLargestCopy(t *testing.T) {
	files := &growingFiles{fakeFiles: newFakeFiles()}
	runner := &scriptRunner{
		runFn: func(ctx context.Context, _, _ []string, _ io.Writer, _ ...string) ([]byte, string, error) {
			files.size.Store(4096)
			<-ctx.Done()
			return nil, "download exceeded limit", errors.New("signal: killed")
		},
	}
	y := newTestYtDLP(fetch.Config{Video: fetch.Tool{Command: []string{"/bin/yt-dlp"}}, CopyMaxSize: 1000}, runner, files, fakePaths{})
	y.copy.sizeCheckInterval = time.Millisecond

	const target = "https://youtu.be/livemill01"
	if _, err := y.Download(t.Context(), target, fetch.MediaVideo, io.Discard); !errors.Is(err, fetch.ErrTooLarge) {
		t.Errorf("Download = %v, want ErrTooLarge", err)
	}
	args := y.copy.getDownloadArguments("copy", target, fetch.MediaVideo)
	output, err := y.copy.runDownload(t.Context(), "copy", args)

	if !errors.Is(err, fetch.ErrTooLarge) || output != "download exceeded limit" {
		t.Errorf("a download that grew to 4096 bytes past a limit of 1000 returned %q, %v", output, err)
	}
	if call := runner.calls[0]; !slices.Contains(call, "--max-filesize") || !slices.Contains(call, "1000") {
		t.Errorf("yt-dlp ran with %v, want --max-filesize 1000", call)
	}
}

type mergingFiles struct {
	*fakeFiles
	checked chan struct{}
	merged  atomic.Bool
}

const mebibyte = 1 << 20

func (f *mergingFiles) ReadDir(string) ([]FileEntry, error) {
	if f.merged.Load() {
		return []FileEntry{{Name: "copy.mp4", Size: 80 * mebibyte}}, nil
	}
	select {
	case f.checked <- struct{}{}:
	default:
	}
	return []FileEntry{
		{Name: "copy.f137.mp4", Size: 60 * mebibyte},
		{Name: "copy.f140.m4a", Size: 20 * mebibyte},
		{Name: "copy.temp.mp4", Size: 100 * mebibyte},
	}, nil
}

func (f *mergingFiles) CopyFile(string, io.Writer) error {
	return nil
}

func TestDownloadLetsYtDLPMergeTheVideoAndTheSoundOfACopyWithinTheLimit(t *testing.T) {
	files := &mergingFiles{fakeFiles: newFakeFiles(), checked: make(chan struct{}, 1)}
	runner := &scriptRunner{
		runFn: func(ctx context.Context, _, _ []string, _ io.Writer, _ ...string) ([]byte, string, error) {
			for range 3 {
				select {
				case <-files.checked:
				case <-ctx.Done():
					return nil, "", errors.New("signal: killed")
				}
			}
			files.merged.Store(true)
			return nil, "", nil
		},
	}
	y := newTestYtDLP(fetch.Config{Video: fetch.Tool{Command: []string{"/bin/yt-dlp"}}, CopyMaxSize: 100 * mebibyte}, runner, files, fakePaths{})
	y.copy.sizeCheckInterval = time.Millisecond

	if _, err := y.Download(t.Context(), "https://youtu.be/mergemill01", fetch.MediaVideo, io.Discard); err != nil {
		t.Errorf("a copy merged from 60 MiB of video and 20 MiB of sound under a limit of 100 MiB returned %v, want no error", err)
	}
}

func TestDownloadReportsACopyYtDLPSkippedForItsSizeAsTooLarge(t *testing.T) {
	runner := &scriptRunner{
		runFn: func(context.Context, []string, []string, io.Writer, ...string) ([]byte, string, error) {
			return nil, "[download] File is larger than max-filesize (5000 bytes > 1000 bytes). Aborting.", nil
		},
	}
	y := newTestYtDLP(fetch.Config{Video: fetch.Tool{Command: []string{"/bin/yt-dlp"}}, CopyMaxSize: 1000}, runner, newFakeFiles(), fakePaths{})

	if _, err := y.Download(t.Context(), "https://youtu.be/bigmill01", fetch.MediaVideo, io.Discard); !errors.Is(err, fetch.ErrTooLarge) {
		t.Errorf("a download yt-dlp skipped for its size returned %v, want %v", err, fetch.ErrTooLarge)
	}
}

func TestDownloadWithoutALimitPassesNoMaxFilesize(t *testing.T) {
	y, runner, _ := newMillVideoFetcher(t)
	timer := &countingTimer{}
	y.copy.clock = timer

	if _, err := y.Download(t.Context(), millVideo, fetch.MediaVideo, io.Discard); err != nil {
		t.Fatalf("Download: %v", err)
	}

	if call := runner.calls[len(runner.calls)-1]; slices.Contains(call, "--max-filesize") {
		t.Errorf("yt-dlp ran with %v, want no --max-filesize without a limit", call)
	}
	if timer.calls != 0 {
		t.Errorf("unlimited download scheduled %d size checks", timer.calls)
	}
}

type countingTimer struct {
	clocktest.Fake
	calls int
}

func (c *countingTimer) StartTimer(d time.Duration) <-chan time.Time {
	c.calls++
	return c.Fake.StartTimer(d)
}

func TestCloseDeletesTheSavedInfoFiles(t *testing.T) {
	y, _, _ := newMillVideoFetcher(t)

	if err := y.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	files, ok := y.files.(*fakeFiles)
	if !ok {
		t.Fatalf("the fetcher keeps files in %T", y.files)
	}
	for name := range files.files {
		if strings.HasPrefix(path.Base(name), "numen-info-") {
			t.Errorf("the temporary folder keeps %s after Close", name)
		}
	}
}

func TestCloseReportsTheSavedInfoDeletionError(t *testing.T) {
	files := newFakeFiles()
	files.deleteErr = errors.New("the file is locked")
	y := newTestYtDLP(fetch.Config{}, &scriptRunner{}, files, fakePaths{})
	if err := y.cacheInfo(millVideo, []byte("{}")); err != nil {
		t.Fatal(err)
	}
	if err := y.Close(); !errors.Is(err, files.deleteErr) {
		t.Errorf("Close = %v, want the deletion error", err)
	}
}

// testYtDLP is the reader of a video site and the copy of its media, which Downloader holds apart.
type testYtDLP struct {
	*ytDLP
	copy *videoCopy
}

func newTestYtDLP(c fetch.Config, runner Runner, files Files, paths Paths) testYtDLP {
	reader, copies := newYtDLP(c, runner, files, paths, ytdlpjson.Output{})
	return testYtDLP{ytDLP: reader, copy: copies}
}

func (y testYtDLP) Download(ctx context.Context, target string, media fetch.Media, into io.Writer) (fetch.Copy, error) {
	return y.copy.Download(ctx, target, media, into)
}

func (y testYtDLP) setClock(source Clock) {
	y.clock = source
	y.copy.clock = source
}
