package download

import (
	"context"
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
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/ytdlp"
)

type ytDLP struct {
	command      program
	sound        program
	runner       Runner
	files        Files
	paths        Paths
	getVersion   func() string
	probeTimeout time.Duration
	clock        Clock
	infoMu       sync.Mutex
	infoCache    map[string]savedInfo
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
		command:      command,
		sound:        resolveProgram(c.Sound, "ffmpeg", runner),
		runner:       runner,
		files:        files,
		paths:        paths,
		getVersion:   nil,
		probeTimeout: defaultProbeTimeout,
		clock:        clock.System{},
		infoMu:       sync.Mutex{},
		infoCache:    make(map[string]savedInfo),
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
		if raw, err := v.files.ReadFile(saved); err == nil {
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
	v.infoMu.Lock()
	v.infoCache[pos] = savedInfo{path: saved, readAt: v.clock.Now()}
	v.infoMu.Unlock()
	return nil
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
		if _, err := v.files.ReadFile(saved); err == nil {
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
		names, err := v.files.ReadDir(into)
		if err != nil {
			return fetch.ErrNothingDownloaded
		}
		found := findWordsFile(names)
		if found == "" {
			return fetch.ErrNothingDownloaded
		}
		raw, err = v.files.ReadFile(v.paths.Join(into, found))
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

func findWordsFile(names []string) string {
	for _, name := range names {
		if strings.HasPrefix(name, "words.") && strings.HasSuffix(name, ".json3") {
			return name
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
		arguments := append(getFormatArguments(media), "--no-playlist", "-o", v.paths.Join(folder, "copy.%(ext)s"))
		arguments = append(arguments, v.getTarget(target)...)
		if where := v.sound.getPath(); where != "" {
			arguments = append([]string{"--ffmpeg-location", where}, arguments...)
		}
		_, combined, err := v.runner.Run(ctx, v.command.command, v.command.env, nil, arguments...)
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return ctxErr
			}
			return fmt.Errorf("%w: %s", err, getLastLine(combined))
		}
		entries, err := v.files.ReadDir(folder)
		if err != nil {
			return err
		}
		if len(entries) != 1 {
			return fmt.Errorf("%w: %s", fetch.ErrNothingDownloaded, getLastLine(combined))
		}
		name := v.paths.Join(folder, entries[0])
		if err := v.files.CopyFile(name, into); err != nil {
			return err
		}
		result = fetch.Copy{MediaType: getMediaType(entries[0]), Extension: path.Ext(entries[0])}
		return nil
	})
	if err != nil {
		return fetch.Copy{}, err
	}
	return result, nil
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
