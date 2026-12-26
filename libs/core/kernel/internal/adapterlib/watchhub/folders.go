package watchhub

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"github.com/rjeczalik/notify"

	"github.com/jiva-studio/numen/libs/shared/pathscope"
)

// limitError says which limit of the system left folders unwatched and how to raise it.
type limitError struct {
	limit, command string
	cause          error
}

func (e *limitError) Error() string {
	return "Linux limit " + e.limit + " reached. Raise it and open the vault again: " + e.command
}

func (e *limitError) Unwrap() error { return e.cause }

func createWatchError(dir string, err error) error {
	switch {
	case errors.Is(err, syscall.ENOSPC):
		return &limitError{
			limit:   "fs.inotify.max_user_watches",
			command: "echo fs.inotify.max_user_watches=524288 | sudo tee /etc/sysctl.d/60-inotify.conf && sudo sysctl --system",
			cause:   err,
		}
	case errors.Is(err, syscall.EMFILE):
		return &limitError{
			limit:   "fs.inotify.max_user_instances",
			command: "echo fs.inotify.max_user_instances=1024 | sudo tee /etc/sysctl.d/60-inotify-instances.conf && sudo sysctl --system",
			cause:   err,
		}
	}
	return fmt.Errorf("watch %s: %w", dir, err)
}

// isUnwatchable reports a folder there is nothing to watch in: it has gone, or it cannot be read.
func isUnwatchable(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) || errors.Is(err, fs.ErrPermission)
}

// watchFolders places a watch of p on dir and on each folder under it. It returns why dir has none; a
// folder under it that gets none is reported to the followers, and the watches placed before it stay.
func (h *Hub) watchFolders(p *osWatch, dir string) error {
	return filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			if entry == nil && path == dir {
				return createWatchError(dir, err)
			}
			return nil
		}
		if !entry.IsDir() {
			return nil
		}
		err = h.system.Watch(path, p.raw, notify.All)
		switch {
		case err == nil:
			return nil
		case path == dir:
			return createWatchError(path, err)
		case isUnwatchable(err):
			return nil
		}
		p.reportFailure(createWatchError(path, err))
		return fs.SkipAll
	})
}

// retryUnwatched tries the folders left without a watch again, for whoever follows the tree anew.
func (h *Hub) retryUnwatched(p *osWatch) {
	if p.takeFailure() == nil {
		return
	}
	if err := h.watchFolders(p, p.dir); err != nil {
		p.reportFailure(err)
	}
}

// watchCreated watches the folder an event of a followed tree says was made or moved in.
func (h *Hub) watchCreated(p *osWatch, event notify.EventInfo) {
	if !h.isPerFolder || !p.isRecursive || event.Event() != notify.Create {
		return
	}
	if info, err := os.Lstat(event.Path()); err != nil || !info.IsDir() {
		return
	}
	if err := h.watchFolders(p, event.Path()); err != nil && !isUnwatchable(err) {
		p.reportFailure(err)
	}
}

// Place returns once the operating system reports what happens in dir, a folder inside a tree
// followed recursively. On Linux the folder made in such a tree is watched when its event arrives, so a
// file written before that goes unreported; the watch placed here is in force when Place returns. A
// limit of the system is reported to the followers and is no error of the folder. FSEvents and
// ReadDirectoryChangesW watch the whole tree and need nothing.
func (h *Hub) Place(dir string) error {
	if h == nil {
		return ErrNoHub
	}
	if !h.isPerFolder {
		return nil
	}
	canonical, err := getCanonicalPath(dir)
	if err != nil {
		return err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for p := range h.placed {
		if !p.isRecursive || !pathscope.IsWithin(p.dir, canonical) {
			continue
		}
		err := h.system.Watch(canonical, p.raw, notify.All)
		if err == nil {
			return nil
		}
		why := createWatchError(dir, err)
		if limit := (*limitError)(nil); !errors.As(why, &limit) {
			return why
		}
		p.reportFailure(why)
		return nil
	}
	return nil
}
