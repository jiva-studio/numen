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
	"strings"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/fetch"
)

// ytDLP reads what a video site publishes with yt-dlp: the info of a video and its captions. It keeps
// the info it read in files, for the copy and the captions to load instead of asking the site again.
type ytDLP struct {
	command      program
	runner       Runner
	files        Files
	paths        Paths
	getVersion   func(ctx context.Context) string
	probeTimeout time.Duration
	clock        Clock
	info         *infoFiles
	output       Output
}

const defaultProbeTimeout = 2 * time.Minute

func newYtDLP(c fetch.Config, runner Runner, files Files, paths Paths, output Output) (*ytDLP, *videoCopy) {
	// The copy loads the info the reader kept.
	command := resolveProgram(c.Video, "yt-dlp", runner)
	v := &ytDLP{
		command:      command,
		runner:       runner,
		files:        files,
		paths:        paths,
		getVersion:   nil,
		probeTimeout: defaultProbeTimeout,
		clock:        clock.System{},
		info:         newInfoFiles(),
		output:       output,
	}
	v.getVersion = keepVersion(v.readVersion)
	copies := &videoCopy{
		command:           command,
		sound:             resolveProgram(c.Sound, "ffmpeg", runner),
		runner:            runner,
		files:             files,
		paths:             paths,
		clock:             clock.System{},
		getTarget:         v.getTarget,
		maxSize:           c.CopyMaxSize,
		sizeCheckInterval: time.Second,
	}
	return v, copies
}

func (v *ytDLP) CanHandle(target string) bool { return isVideoSite(target) && v.command.isPresent() }

func (v *ytDLP) GetDownloadModel(ctx context.Context, _ string) fetch.Model {
	return fetch.Model{Tool: "yt-dlp", Version: v.getVersion(ctx), Producer: producerCaptions}
}

func keepVersion(read func(ctx context.Context) string) func(ctx context.Context) string {
	var mu sync.Mutex
	var value string
	var isRead bool
	return func(ctx context.Context) string {
		mu.Lock()
		defer mu.Unlock()
		if isRead {
			return value
		}
		value = read(ctx)
		// A probe the caller cut short is not kept.
		isRead = ctx.Err() == nil
		return value
	}
}

func (v *ytDLP) readVersion(parent context.Context) string {
	if !v.command.isPresent() {
		return ""
	}
	ctx, cancel := context.WithTimeout(parent, v.probeTimeout)
	defer cancel()
	output, err := run(ctx, v.runner, v.command, nil, "--version")
	// gomutants:disable-next-line BRANCH_IF reason="A failed run returns nil output, which trims to an empty string."
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(output))
}

func (v *ytDLP) readInfo(ctx context.Context, pos string) ([]byte, error) {
	if saved, ok := v.info.Get(pos, v.clock.Now()); ok {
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

	// gomutants:disable-next-line EXPRESSION_REMOVE,CONDITIONALS_NEGATION reason="The completed run already used the same runner."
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
	return v.deleteInfo(v.info.Put(pos, saved, v.clock.Now()))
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
	return v.deleteInfo(v.info.TakeAll())
}

func (v *ytDLP) getTarget(pos string) []string {
	if saved, ok := v.info.Get(pos, v.clock.Now()); ok {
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
	info, err := v.output.ParseInfo(output)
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
		// gomutants:disable-next-line BRANCH_IF reason="ReadDir returns no entries on failure. A missing words file gives the same error."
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
	cues, err := v.output.ParseCues(raw)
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

func (v *ytDLP) readFile(name string) ([]byte, error) {
	var into bytes.Buffer
	err := v.files.CopyFile(name, &into)
	return into.Bytes(), err
}

func getNoCopyError(combined string) error {
	// yt-dlp says "File is larger than max-filesize" when it skips a file whose declared size passes the limit.
	if strings.Contains(combined, "max-filesize") {
		return &fetch.OutputError{Reason: fetch.ErrTooLarge, Output: getLastLine(combined)}
	}
	return &fetch.OutputError{Reason: fetch.ErrNothingDownloaded, Output: getLastLine(combined)}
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
	// gomutants:disable-next-line CONDITIONALS_BOUNDARY,INTEGER_INCREMENT reason="At index zero the fallback returns the same first track."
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
