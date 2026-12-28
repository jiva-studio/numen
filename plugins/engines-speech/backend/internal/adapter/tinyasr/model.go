package tinyasr

import (
	"sync"
	"unsafe"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/ports"
)

// Model is a loaded recognizer with the speech detector. Several recognitions may run on it.
type Model struct {
	library *Library
	handle  unsafe.Pointer
	close   func() error
}

// Open loads the recognizer and the speech detector from their files.
func (l *Library) Open(recognizer, detector string) (*Model, error) {
	model := &Model{library: l, handle: nil, close: nil}
	_, err := l.run(func(text *unsafe.Pointer) int32 {
		return l.functions.openModel(recognizer, detector, countThreads(), &model.handle, text)
	})
	if err != nil {
		return nil, err
	}
	model.close = sync.OnceValue(func() error {
		_, err := l.run(func(*unsafe.Pointer) int32 { return l.functions.closeModel(model.handle) })
		return err
	})
	return model, nil
}

// Close frees the model. The recognitions over it are closed first.
func (m *Model) Close() error { return m.close() }

// OpenLive starts the recognition of sound that is still coming, in the language of the code.
func (m *Model) OpenLive(code string) (ports.Live, error) {
	live, err := m.openRun(m.library.functions.closeLive, func(handle, text *unsafe.Pointer) int32 {
		return m.library.functions.openLive(m.handle, code, handle, text)
	})
	if err != nil {
		return nil, err
	}
	return Live{recognition: live, push: m.library.functions.pushLive, finish: m.library.functions.finishLive}, nil
}

// OpenFile starts the recognition of a recording, in the language of the code.
func (m *Model) OpenFile(code string) (ports.File, error) {
	file, err := m.openRun(m.library.functions.closeFile, func(handle, text *unsafe.Pointer) int32 {
		return m.library.functions.openFile(m.handle, code, handle, text)
	})
	if err != nil {
		return nil, err
	}
	functions := m.library.functions
	return File{recognition: file, push: functions.pushFile, finish: functions.finishFile, readPiece: functions.readPiece}, nil
}

// recognition is one native recognition. call makes its calls on a thread of its own.
type recognition struct {
	handle unsafe.Pointer
	call   func(func(text *unsafe.Pointer) int32) (string, error)
	close  func() error
}

func (m *Model) openRun(free func(unsafe.Pointer) int32, open func(handle, text *unsafe.Pointer) int32) (*recognition, error) {
	thread := startThread()
	call := func(call func(text *unsafe.Pointer) int32) (text string, err error) {
		thread.run(func() { text, err = m.library.run(call) })
		return text, err
	}
	r := &recognition{handle: nil, call: call, close: nil}
	if _, err := call(func(text *unsafe.Pointer) int32 { return open(&r.handle, text) }); err != nil {
		thread.stop()
		return nil, err
	}
	r.close = sync.OnceValue(func() error {
		_, err := call(func(*unsafe.Pointer) int32 { return free(r.handle) })
		thread.stop()
		return err
	})
	return r, nil
}

// Close ends the recognition.
func (r *recognition) Close() error { return r.close() }
