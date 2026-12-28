package service

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/command"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/address"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/fetch"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/usecase/link"
)

// The commands the plugin declares, and the shared command it handles.
const (
	commandImport        = "link.import"
	commandCreateText    = command.CreateText
	commandDownloadMedia = "link.downloadMedia"
	commandDeleteMedia   = "link.deleteMedia"
)

// argumentAddress is the argument of link.import that holds the web address.
const argumentAddress = "address"

const megabyte = 1 << 20

func newCommands(links useCases) (*command.Registry, error) {
	commands := command.New()
	for id, run := range map[string]command.Run{
		commandImport:        newImportCommand(links.notes),
		commandCreateText:    newDownloadTextCommand(links.notes, links.texts),
		commandDownloadMedia: newDownloadCopyCommand(links.notes, links.copies),
		commandDeleteMedia:   newDeleteCopyCommand(links.notes, links.copies),
	} {
		// gomutants:disable-next-line BRANCH_IF reason="registering distinct static command IDs on a new registry cannot fail"
		if err := commands.Add(id, run); err != nil {
			return nil, err
		}
	}
	return commands, nil
}

func newImportCommand(notes *link.Notes) command.Run {
	return func(ctx context.Context, req command.Request) (command.Result, error) {
		found, isFound, err := notes.FindOrCreate(ctx, "", "", req.Arguments.GetString(argumentAddress))
		if err != nil {
			return command.Result{}, newCommandError(req.Path, err)
		}
		if isFound {
			return newResult("command.open", found.Path, found.Path), nil
		}
		return newResult("command.create", found.Path, found.Path), nil
	}
}

func newDownloadTextCommand(notes *link.Notes, texts *link.TextFetch) command.Run {
	return func(ctx context.Context, req command.Request) (command.Result, error) {
		found, err := notes.Read(ctx, req.Path)
		if err != nil {
			return command.Result{}, newCommandError(req.Path, err)
		}
		if err := texts.StartTextFetch(ctx, found); err != nil {
			return command.Result{}, newCommandError(req.Path, err)
		}
		return newResult("command.fetchText", req.Path, ""), nil
	}
}

func newDownloadCopyCommand(notes *link.Notes, copies *link.MediaCopy) command.Run {
	return func(ctx context.Context, req command.Request) (command.Result, error) {
		media, err := getMedia(req.ItemID)
		if err != nil {
			return command.Result{}, err
		}
		found, err := notes.Read(ctx, req.Path)
		if err != nil {
			return command.Result{}, newCommandError(req.Path, err)
		}
		size, isStarted, err := copies.StartMediaCopy(ctx, found, media)
		if errors.Is(err, link.ErrBeingFetched) {
			return newResult("command.mediaDownloading", req.Path, ""), nil
		}
		if err != nil {
			return command.Result{}, newCommandError(req.Path, err)
		}
		if !isStarted {
			return newDownloadedResult(req.Path, size), nil
		}
		return newResult("command.downloadMedia", req.Path, ""), nil
	}
}

func newDeleteCopyCommand(notes *link.Notes, copies *link.MediaCopy) command.Run {
	return func(ctx context.Context, req command.Request) (command.Result, error) {
		found, err := notes.Read(ctx, req.Path)
		if err != nil {
			return command.Result{}, newCommandError(req.Path, err)
		}
		if err := copies.DeleteCopy(ctx, found); err != nil {
			return command.Result{}, err
		}
		return newResult("command.deleteMedia", req.Path, ""), nil
	}
}

func newResult(message, path, openedPath string) command.Result {
	return command.Result{Message: message, Params: map[string]string{"path": path}, OpenedPath: openedPath}
}

func newDownloadedResult(path string, size int64) command.Result {
	if size < megabyte {
		return command.Result{
			Message: "command.mediaDownloadedBytes", Params: map[string]string{"path": path, "bytes": strconv.FormatInt(size, 10)}, OpenedPath: "",
		}
	}
	return command.Result{
		Message:    "command.mediaDownloadedMegabytes",
		Params:     map[string]string{"path": path, "megabytes": strconv.FormatInt(size/megabyte, 10)},
		OpenedPath: "",
	}
}

func newCommandError(path string, err error) error {
	taken, isTaken := errors.AsType[*link.PathTakenError](err)
	switch {
	case isTaken:
		return &command.FailedError{
			Message: "error.pathTaken", Params: map[string]string{"path": taken.Path, "address": string(taken.Address)}, Err: err,
		}
	case errors.Is(err, link.ErrNotALink) && errors.Is(err, address.ErrNotAURL):
		return &command.FailedError{Message: "error.invalidLinkAddress", Params: map[string]string{"path": path}, Err: err}
	case errors.Is(err, link.ErrNotALink):
		return &command.FailedError{Message: "error.notALinkNote", Params: map[string]string{"path": path}, Err: err}
	case errors.Is(err, address.ErrNotAURL):
		return &command.FailedError{Message: "error.notAnAddress", Params: nil, Err: err}
	case errors.Is(err, link.ErrBeingFetched):
		return &command.FailedError{Message: "error.beingFetched", Params: nil, Err: err}
	case errors.Is(err, link.ErrNotCopyable):
		return &command.FailedError{Message: "error.notCopyable", Params: nil, Err: err}
	}
	return err
}

func getMedia(item string) (fetch.Media, error) {
	// A run with no item, as numen makes, downloads the video.
	media, isKnown := fetch.ParseMedia(item)
	if !isKnown {
		return "", fmt.Errorf("%w: %s offers no item %q", command.ErrBadArguments, commandDownloadMedia, item)
	}
	return media, nil
}
