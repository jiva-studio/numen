//go:build !numen_speech_static

package tinyasr

import (
	"errors"
	"os"
	"strings"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"
)

// envPanicLibrary names a library built with the feature test-panic, whose function numen_speech_panic panics.
const envPanicLibrary = "NUMEN_SPEECH_PANIC_LIBRARY"

func TestAPanicOfTheLibraryIsAnErrorOnEveryThread(t *testing.T) {
	path := os.Getenv(envPanicLibrary)
	if path == "" {
		t.Skip(envPanicLibrary + " names no library")
	}
	library, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	find, err := openSymbols(path)
	if err != nil {
		t.Fatal(err)
	}
	address, err := find("numen_speech_panic")
	if err != nil {
		t.Fatal(err)
	}
	var panicIn func(isOnWorker bool, text *unsafe.Pointer) int32
	purego.RegisterFunc(&panicIn, address)
	for _, isOnWorker := range []bool{false, true} {
		_, err := library.run(func(text *unsafe.Pointer) int32 { return panicIn(isOnWorker, text) })
		if !errors.Is(err, ErrPanicked) || !strings.Contains(err.Error(), "panicked: ") {
			t.Errorf("a panic, on a worker thread: %v, came back as %v", isOnWorker, err)
		}
	}
}

func TestALibraryThatIsNotThereIsNotAvailable(t *testing.T) {
	engine := NewEngine("nowhere/libnumen_speech.so")
	if engine.IsAvailable() {
		t.Error("the library is said to be there")
	}
	if _, err := engine.Open("model", "detector"); err == nil {
		t.Error("a model was opened without the library")
	}
}
