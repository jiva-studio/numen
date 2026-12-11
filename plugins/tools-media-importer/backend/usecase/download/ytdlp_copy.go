package download

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"strconv"
	"sync"
	"time"

	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/fetch"
)

// videoCopy copies the media of a video site with yt-dlp, the video or the sound alone, and stops a copy
// that grows past the size limit.
type videoCopy struct {
	command           program
	sound             program
	runner            Runner
	files             Files
	paths             Paths
	clock             Clock
	getTarget         func(address string) []string
	maxSize           int64
	sizeCheckInterval time.Duration
}

func (c *videoCopy) CanHandle(target string) bool {
	return IsVideoSite(target) && c.command.isPresent()
}

func (c *videoCopy) Download(ctx context.Context, target string, media fetch.Media, into io.Writer) (fetch.Copy, error) {
	var result fetch.Copy
	err := c.files.WithTempDir("numen-copy-", func(folder string) error {
		combined, err := c.runDownload(ctx, folder, c.getDownloadArguments(folder, target, media))
		if err != nil {
			return err
		}
		entries, err := c.files.ReadDir(folder)
		if err != nil {
			return err
		}
		if len(entries) != 1 {
			return getNoCopyError(combined)
		}
		name := c.paths.Join(folder, entries[0].Name)
		if err := c.files.CopyFile(name, into); err != nil {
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

func (c *videoCopy) getDownloadArguments(folder, target string, media fetch.Media) []string {
	arguments := append(getFormatArguments(media), "--no-playlist", "-o", c.paths.Join(folder, "copy.%(ext)s"))
	if c.maxSize > 0 {
		arguments = append(arguments, "--max-filesize", strconv.FormatInt(c.maxSize, 10))
	}
	arguments = append(arguments, c.getTarget(target)...)
	if where := c.sound.getPath(); where != "" {
		arguments = append([]string{"--ffmpeg-location", where}, arguments...)
	}
	return arguments
}

func (c *videoCopy) runDownload(ctx context.Context, folder string, arguments []string) (string, error) {
	// --max-filesize alone lets through a live stream and a file whose size the site does not declare.
	running, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	var watching sync.WaitGroup
	if c.maxSize > 0 {
		watching.Go(func() { c.watchFileSize(running, folder, stop) })
	}
	_, combined, err := c.runner.Run(running, c.command.command, c.command.env, nil, arguments...)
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

func (c *videoCopy) watchFileSize(ctx context.Context, folder string, stop context.CancelCauseFunc) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.clock.StartTimer(c.sizeCheckInterval):
			if size, err := c.getLargestFileSize(folder); err == nil && size > c.maxSize {
				stop(fmt.Errorf("%w: %d bytes", fetch.ErrTooLarge, size))
				return
			}
		}
	}
}

func (c *videoCopy) getLargestFileSize(folder string) (int64, error) {
	// The copy is one file; while yt-dlp merges, the video, the sound and the merged output sit side by side.
	entries, err := c.files.ReadDir(folder)
	var size int64
	for _, entry := range entries {
		size = max(size, entry.Size)
	}
	return size, err
}
