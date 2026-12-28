// Package tinyasr recognizes speech with the native library of the plugin, whose source is in native/. It loads the
// library from a file, or finds its functions in the program where the library is linked in (the build tag
// numen_speech_static).
package tinyasr

import (
	"encoding/json"
	"errors"
	"fmt"
	"unsafe"

	"github.com/ebitengine/purego"
)

// ErrPanicked is a call the recognizer panicked in. The recognition it was made on accepts no other call.
var ErrPanicked = errors.New("the speech recognizer panicked")

var errFailed = errors.New("the speech recognizer failed")

// The outcomes of a call, as native/src/lib.rs numbers them.
const (
	statusOK       = 0
	statusPanicked = 2
)

type functions struct {
	openModel     func(recognizer, detector string, threads uint32, model, text *unsafe.Pointer) int32
	listLanguages func(model unsafe.Pointer, text *unsafe.Pointer) int32
	closeModel    func(model unsafe.Pointer) int32
	openLive      func(model unsafe.Pointer, language string, live, text *unsafe.Pointer) int32
	pushLive      func(live unsafe.Pointer, sound *float32, count uintptr, text *unsafe.Pointer) int32
	finishLive    func(live unsafe.Pointer, text *unsafe.Pointer) int32
	closeLive     func(live unsafe.Pointer) int32
	openFile      func(model unsafe.Pointer, language string, file, text *unsafe.Pointer) int32
	pushFile      func(file unsafe.Pointer, sound *float32, count uintptr, text *unsafe.Pointer) int32
	finishFile    func(file unsafe.Pointer, text *unsafe.Pointer) int32
	readPiece     func(file unsafe.Pointer, text *unsafe.Pointer) int32
	closeFile     func(file unsafe.Pointer) int32
	freeText      func(text unsafe.Pointer)
}

// Library is the native library.
type Library struct {
	functions functions
}

// findSymbol returns the address of a function of the library.
type findSymbol func(name string) (uintptr, error)

// Load loads the library of the file at path. A library linked into the program reads no file.
func Load(path string) (*Library, error) {
	find, err := openSymbols(path)
	if err != nil {
		return nil, fmt.Errorf("load the speech library: %w", err)
	}
	library := &Library{functions: functions{}} //nolint:exhaustruct // every function is registered below
	f := &library.functions
	for name, function := range map[string]any{
		"numen_speech_open_model": &f.openModel, "numen_speech_list_languages": &f.listLanguages, "numen_speech_close_model": &f.closeModel,
		"numen_speech_open_live": &f.openLive, "numen_speech_push_live": &f.pushLive, "numen_speech_finish_live": &f.finishLive, "numen_speech_close_live": &f.closeLive,
		"numen_speech_open_file": &f.openFile, "numen_speech_push_file": &f.pushFile, "numen_speech_finish_file": &f.finishFile,
		"numen_speech_read_piece": &f.readPiece, "numen_speech_close_file": &f.closeFile, "numen_speech_free_text": &f.freeText,
	} {
		address, err := find(name)
		if err != nil {
			return nil, fmt.Errorf("find %s in the speech library: %w", name, err)
		}
		purego.RegisterFunc(function, address)
	}
	return library, nil
}

// run makes one call and returns the text it left.
func (l *Library) run(call func(text *unsafe.Pointer) int32) (string, error) {
	var left unsafe.Pointer
	status := call(&left)
	text := readText(left)
	l.functions.freeText(left)
	switch status {
	case statusOK:
		return text, nil
	case statusPanicked:
		return "", fmt.Errorf("%w: %s", ErrPanicked, text)
	default:
		return "", fmt.Errorf("%w: %s", errFailed, text)
	}
}

func readText(text unsafe.Pointer) string {
	if text == nil {
		return ""
	}
	size := 0
	for *(*byte)(unsafe.Add(text, size)) != 0 {
		size++
	}
	return string(unsafe.Slice((*byte)(text), size))
}

func parseResult(text string, result any) error {
	if err := json.Unmarshal([]byte(text), result); err != nil {
		return fmt.Errorf("read the result of the speech recognizer: %w", err)
	}
	return nil
}
