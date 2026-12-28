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
	once    sync.Once
	err     error
}

// Open loads the recognizer and the speech detector from their files.
func (l *Library) Open(recognizer, detector string) (*Model, error) {
	model := &Model{library: l, handle: nil, once: sync.Once{}, err: nil}
	_, err := l.run(func(text *unsafe.Pointer) int32 {
		return l.functions.openModel(recognizer, detector, countThreads(), &model.handle, text)
	})
	if err != nil {
		return nil, err
	}
	return model, nil
}

// ListLanguages returns the codes of the languages the model recognizes.
func (m *Model) ListLanguages() ([]string, error) {
	text, err := m.library.run(func(text *unsafe.Pointer) int32 { return m.library.functions.listLanguages(m.handle, text) })
	if err != nil {
		return nil, err
	}
	var codes []string
	return codes, parseResult(text, &codes)
}

// Close frees the model. The recognitions over it are closed first.
func (m *Model) Close() error {
	m.once.Do(func() {
		_, m.err = m.library.run(func(*unsafe.Pointer) int32 { return m.library.functions.closeModel(m.handle) })
	})
	return m.err
}

// OpenLive starts the recognition of sound that is still coming, in the language of the code.
func (m *Model) OpenLive(code string) (ports.Live, error) {
	live, err := m.openRun(m.library.functions.closeLive, func(handle, text *unsafe.Pointer) int32 {
		return m.library.functions.openLive(m.handle, code, handle, text)
	})
	if err != nil {
		return nil, err
	}
	return Live{recognition: live}, nil
}

// OpenFile starts the recognition of a recording, in the language of the code.
func (m *Model) OpenFile(code string) (ports.File, error) {
	file, err := m.openRun(m.library.functions.closeFile, func(handle, text *unsafe.Pointer) int32 {
		return m.library.functions.openFile(m.handle, code, handle, text)
	})
	if err != nil {
		return nil, err
	}
	return File{recognition: file}, nil
}

// recognition is one native recognition with the thread its calls run on.
type recognition struct {
	library *Library
	handle  unsafe.Pointer
	free    func(unsafe.Pointer) int32
	thread  *thread
	once    sync.Once
	err     error
}

func (m *Model) openRun(free func(unsafe.Pointer) int32, open func(handle, text *unsafe.Pointer) int32) (*recognition, error) {
	r := &recognition{library: m.library, handle: nil, free: free, thread: startThread(), once: sync.Once{}, err: nil}
	if _, err := r.call(func(text *unsafe.Pointer) int32 { return open(&r.handle, text) }); err != nil {
		r.thread.stop()
		return nil, err
	}
	return r, nil
}

func (r *recognition) call(call func(text *unsafe.Pointer) int32) (text string, err error) {
	r.thread.run(func() { text, err = r.library.run(call) })
	return text, err
}

// Close ends the recognition.
func (r *recognition) Close() error {
	r.once.Do(func() {
		_, r.err = r.call(func(*unsafe.Pointer) int32 { return r.free(r.handle) })
		r.thread.stop()
	})
	return r.err
}
