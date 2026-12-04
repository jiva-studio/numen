package download

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/fetch"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/ytdlp"
)

type ytDLP struct {
	command           program
	sound             program
	runner            Runner
	files             Files
	paths             Paths
	getVersion        func() string
	probeTimeout      time.Duration
	clock             Clock
	infoMu            sync.Mutex
	infoCache         map[string]savedInfo
	maxSize           int64
	sizeCheckInterval time.Duration
}

type savedInfo struct {
	path   string
	readAt time.Time
}

const defaultProbeTimeout = 2 * time.Minute

// infoLifetime stays well under the six hours after which YouTube stops serving the signed format URLs
// that the saved info holds.
const infoLifetime = time.Hour

func newYtDLP(c fetch.Config, runner Runner, files Files, paths Paths) *ytDLP {
	command := resolveProgram(c.Video, "yt-dlp", runner)
	v := &ytDLP{
		command:           command,
		sound:             resolveProgram(c.Sound, "ffmpeg", runner),
		runner:            runner,
		files:             files,
		paths:             paths,
		getVersion:        nil,
		probeTimeout:      defaultProbeTimeout,
		clock:             clock.System{},
		infoMu:            sync.Mutex{},
		infoCache:         make(map[string]savedInfo),
		maxSize:           c.CopyMaxSize,
		sizeCheckInterval: time.Second,
	}
	v.getVersion = sync.OnceValue(v.readVersion)
	return v
}

func (v *ytDLP) CanHandle(target string) bool { return isVideoSite(target) && v.command.isPresent() }

func (v *ytDLP) GetDownloadModel(string) fetch.Model {
	return fetch.Model{Tool: "yt-dlp", Version: v.getVersion(), Producer: producerCaptions}
}

func (v *ytDLP) readVersion() string {
	if !v.command.isPresent() {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), v.probeTimeout)
	defer cancel()
	output, err := run(ctx, v.runner, v.command, nil, "--version")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(output))
}

func (v *ytDLP) readInfo(ctx context.Context, pos string) ([]byte, error) {
	if saved, ok := v.getSavedInfo(pos); ok {
		if raw, err := v.readFile(saved); err == nil {
			return raw, nil
		}
	}

	probing, cancel := context.WithTimeout(ctx, v.probeTimeout)
	defer cancel()
	output, err := run(probing, v.runner, v.command, nil, "--dump-single-json", "--no-playlist", pos)
	if err != nil {
		return nil, err
	}

	if err := v.cacheInfo(pos, output); err != nil && v.runner != nil {
		v.runner.ReportError("keep the info of "+pos, err)
	}

	return output, nil
}

func (v *ytDLP) cacheInfo(pos string, output []byte) error {
	saved, err := v.files.WriteTemp("numen-info-*.json", output)
	if err != nil {
		return err
	}
	now := v.clock.Now()
	v.infoMu.Lock()
	stale := v.takeStaleInfo(pos, now)
	v.infoCache[pos] = savedInfo{path: saved, readAt: now}
	v.infoMu.Unlock()
	return v.deleteInfo(stale)
}

func (v *ytDLP) takeStaleInfo(pos string, now time.Time) []string {
	var stale []string
	for one, saved := range v.infoCache {
		if one == pos || now.Sub(saved.readAt) >= infoLifetime {
			stale = append(stale, saved.path)
			delete(v.infoCache, one)
		}
	}
	return stale
}

func (v *ytDLP) deleteInfo(paths []string) error {
	errs := make([]error, 0, len(paths))
	for _, saved := range paths {
		errs = append(errs, v.files.Delete(saved))
	}
	return errors.Join(errs...)
}

// Close deletes the info files it saved.
func (v *ytDLP) Close() error {
	v.infoMu.Lock()
	saved := make([]string, 0, len(v.infoCache))
	for _, one := range v.infoCache {
		saved = append(saved, one.path)
	}
	clear(v.infoCache)
	v.infoMu.Unlock()
	return v.deleteInfo(saved)
}

func (v *ytDLP) getSavedInfo(pos string) (string, bool) {
	v.infoMu.Lock()
	saved, ok := v.infoCache[pos]
	v.infoMu.Unlock()
	if !ok || v.clock.Now().Sub(saved.readAt) >= infoLifetime {
		return "", false
	}
	return saved.path, true
}

func (v *ytDLP) getTarget(pos string) []string {
	if saved, ok := v.getSavedInfo(pos); ok {
		if err := v.files.CopyFile(saved, io.Discard); err == nil {
			return []string{"--load-info-json", saved}
		}
	}
	return []string{pos}
}

func (v *ytDLP) GetMetadata(ctx context.Context, target string) (fetch.Metadata, error) {
	output, err := v.readInfo(ctx, target)
	if err != nil {
		return fetch.Metadata{}, err
	}
	info, err := ytdlp.ParseInfo(output)
	if err != nil {
		return fetch.Metadata{}, fmt.Errorf("what yt-dlp output about %s: %w", target, err)
	}
	return fetch.Metadata{
		Title:       info.Title,
		Length:      info.Length,
		Language:    info.Language,
		Bytes:       info.Bytes,
		Captions:    info.Captions,
		IsAutomatic: info.IsAutomatic,
	}, nil
}

func (v *ytDLP) GetText(ctx context.Context, target string, want fetch.PreferredCaptions) (fetch.Text, error) {
	meta, err := v.GetMetadata(ctx, target)
	if err != nil {
		return fetch.Text{}, err
	}
	cues, err := v.fetchSubtitles(ctx, target, chooseLanguage(meta, want.Languages, want.IsAutomatic))
	if err != nil {
		return fetch.Text{}, err
	}
	return fetch.Text{
		Producer: producerCaptions,
		Cues:     cues,
		Prose:    "",
		Title:    meta.Title,
		Length:   meta.Length,
	}, nil
}

func (v *ytDLP) fetchSubtitles(ctx context.Context, pos string, language string) ([]fetch.Cue, error) {
	if language == "" {
		return nil, fetch.ErrNothingDownloaded
	}
	var raw []byte
	err := v.files.WithTempDir("numen-words-", func(into string) error {
		arguments := append([]string{
			"--skip-download", "--write-subs", "--write-auto-subs",
			"--sub-langs", language, "--sub-format", "json3",
			"--no-playlist", "-o", v.paths.Join(into, "words"),
		}, v.getTarget(pos)...)
		if _, err := run(ctx, v.runner, v.command, nil, arguments...); err != nil {
			return err
		}
		entries, err := v.files.ReadDir(into)
		if err != nil {
			return fetch.ErrNothingDownloaded
		}
		found := findWordsFile(entries)
		if found == "" {
			return fetch.ErrNothingDownloaded
		}
		raw, err = v.readFile(v.paths.Join(into, found))
		return err
	})
	if err != nil {
		return nil, err
	}
	cues, err := ytdlp.ParseCues(raw)
	if err != nil {
		return nil, err
	}
	if len(cues) == 0 {
		return nil, fetch.ErrNothingDownloaded
	}
	out := make([]fetch.Cue, len(cues))
	for i, cue := range cues {
		out[i] = fetch.Cue(cue)
	}
	return out, nil
}

func findWordsFile(entries []FileEntry) string {
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name, "words.") && strings.HasSuffix(entry.Name, ".json3") {
			return entry.Name
		}
	}
	return ""
}

const copyFormat = "bestvideo[vcodec^=avc1]+bestaudio[acodec^=mp4a]/" +
	"best[vcodec!=none][acodec!=none]/bestvideo*+bestaudio/best"

// soundFormat is the sound alone, in an MPEG-4 container where the site has one.
const soundFormat = "bestaudio[acodec^=mp4a]/bestaudio"

func getFormatArguments(media fetch.Media) []string {
	if media == fetch.MediaAudio {
		return []string{"-f", soundFormat}
	}
	return []string{"-f", copyFormat, "--merge-output-format", "mp4"}
}

func (v *ytDLP) Download(ctx context.Context, target string, media fetch.Media, into io.Writer) (fetch.Copy, error) {
	var result fetch.Copy
	err := v.files.WithTempDir("numen-copy-", func(folder string) error {
		combined, err := v.runDownload(ctx, folder, v.getDownloadArguments(folder, target, media))
		if err != nil {
			return err
		}
		entries, err := v.files.ReadDir(folder)
		if err != nil {
			return err
		}
		if len(entries) != 1 {
			return getNoCopyError(combined)
		}
		name := v.paths.Join(folder, entries[0].Name)
		if err := v.files.CopyFile(name, into); err != nil {
			return err
		}
		result = fetch.Copy{MediaType: getMediaType(entries[0].Name), Extension: path.Ext(entries[0].Name)}
		return nil
	})
	if err != nil {
		return fetch.Copy{}, err
	}
	return result, nil
}

func (v *ytDLP) getDownloadArguments(folder, target string, media fetch.Media) []string {
	arguments := append(getFormatArguments(media), "--no-playlist", "-o", v.paths.Join(folder, "copy.%(ext)s"))
	if v.maxSize > 0 {
		arguments = append(arguments, "--max-filesize", strconv.FormatInt(v.maxSize, 10))
	}
	arguments = append(arguments, v.getTarget(target)...)
	if where := v.sound.getPath(); where != "" {
		arguments = append([]string{"--ffmpeg-location", where}, arguments...)
	}
	return arguments
}

// runDownload runs yt-dlp into folder and stops it once the folder holds more than a copy may be:
// --max-filesize alone lets through a live stream and a file whose size the site does not declare.
func (v *ytDLP) runDownload(ctx context.Context, folder string, arguments []string) (string, error) {
	running, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	var watching sync.WaitGroup
	if v.maxSize > 0 {
		watching.Go(func() { v.watchFolderSize(running, folder, stop) })
	}
	_, combined, err := v.runner.Run(running, v.command.command, v.command.env, nil, arguments...)
	stop(nil)
	watching.Wait()
	if err == nil {
		return combined, nil
	}
	if cause := context.Cause(running); errors.Is(cause, fetch.ErrTooLarge) {
		return combined, cause
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return combined, ctxErr
	}
	return combined, fmt.Errorf("%w: %s", err, getLastLine(combined))
}

func (v *ytDLP) watchFolderSize(ctx context.Context, folder string, stop context.CancelCauseFunc) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-v.clock.StartTimer(v.sizeCheckInterval):
			if size, err := v.getFolderSize(folder); err == nil && size > v.maxSize {
				stop(fmt.Errorf("%w: %d bytes", fetch.ErrTooLarge, size))
				return
			}
		}
	}
}

func (v *ytDLP) getFolderSize(folder string) (int64, error) {
	entries, err := v.files.ReadDir(folder)
	var size int64
	for _, entry := range entries {
		size += entry.Size
	}
	return size, err
}

func (v *ytDLP) readFile(name string) ([]byte, error) {
	var into bytes.Buffer
	err := v.files.CopyFile(name, &into)
	return into.Bytes(), err
}

// getNoCopyError is why yt-dlp left no copy: it says "File is larger than max-filesize" when it skips one
// whose declared size passes the limit.
func getNoCopyError(combined string) error {
	if strings.Contains(combined, "max-filesize") {
		return fmt.Errorf("%w: %s", fetch.ErrTooLarge, getLastLine(combined))
	}
	return fmt.Errorf("%w: %s", fetch.ErrNothingDownloaded, getLastLine(combined))
}

// mediaTypeMP4Audio is the media type of the audio containers of MPEG-4.
const mediaTypeMP4Audio = "audio/mp4"

func getMediaType(name string) string {
	extension := strings.ToLower(path.Ext(name))
	if mediaType := getAudioMediaType(extension); mediaType != "" {
		return mediaType
	}
	switch extension {
	case ".mp4":
		return "video/mp4"
	case ".webm":
		return "video/webm"
	}
	return "application/octet-stream"
}

func getAudioMediaType(extension string) string {
	switch extension {
	case ".aac":
		return "audio/aac"
	case ".aif", ".aiff":
		return "audio/aiff"
	case ".alac":
		return "audio/alac"
	case ".flac":
		return "audio/flac"
	case ".m4a", ".m4b", ".m4p":
		return mediaTypeMP4Audio
	case ".mp3":
		return "audio/mpeg"
	case ".oga", ".ogg":
		return "audio/ogg"
	case ".opus":
		return "audio/opus"
	case ".wav":
		return "audio/wav"
	case ".weba":
		return "audio/webm"
	}
	return ""
}

func chooseLanguage(meta fetch.Metadata, languages []string, automatic bool) string {
	tracks := meta.Captions
	if len(tracks) == 0 && automatic {
		tracks = meta.IsAutomatic
	}
	if len(tracks) == 0 {
		return ""
	}
	for _, wanted := range append(append([]string(nil), languages...), meta.Language) {
		if one := slices.IndexFunc(tracks, matchLanguage(wanted)); one >= 0 {
			return tracks[one]
		}
	}
	if one := slices.IndexFunc(tracks, isOriginalTrack); one >= 0 {
		return tracks[one]
	}
	return tracks[0]
}

func matchLanguage(language string) func(string) bool {
	return func(track string) bool { return track == language || track == language+"-orig" }
}

func isOriginalTrack(track string) bool { return strings.HasSuffix(track, "-orig") }

func isVideoSite(pos string) bool {
	address, err := url.Parse(pos)
	if err != nil {
		return false
	}
	switch strings.TrimPrefix(address.Hostname(), "www.") {
	case "youtube.com", "m.youtube.com", "music.youtube.com", "youtube-nocookie.com", "youtu.be":
		return true
	}
	return false
}
