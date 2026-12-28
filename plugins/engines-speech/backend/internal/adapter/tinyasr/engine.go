package tinyasr

import (
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/ports"
)

// Engine opens models with the library of the file at a path, which it loads with the first model.
type Engine struct {
	path string
	load func() (*Library, error)
}

// NewEngine returns the engine of the library at path.
func NewEngine(path string) *Engine {
	return &Engine{path: path, load: sync.OnceValues(func() (*Library, error) { return Load(path) })}
}

// IsAvailable reports whether the library is on this device.
func (e *Engine) IsAvailable() bool {
	if isLinkedIn {
		return true
	}
	_, err := os.Stat(e.path)
	return err == nil
}

// Open loads the recognizer and the speech detector from their files.
func (e *Engine) Open(recognizer, detector string) (ports.Recognizer, error) {
	library, err := e.load()
	if err != nil {
		return nil, err
	}
	model, err := library.Open(recognizer, detector)
	if err != nil {
		return nil, err
	}
	return model, nil
}

// FindLibraryPath returns the path of the library of the running program.
func FindLibraryPath() (string, error) {
	program, err := os.Executable()
	if err != nil {
		return "", err
	}
	return GetLibraryPath(program), nil
}

// GetLibraryPath returns where the archive of the plugin holds the library: beside the folder of the program.
func GetLibraryPath(program string) string {
	name := map[string]string{"windows": "numen_speech.dll", "darwin": "libnumen_speech.dylib"}[runtime.GOOS]
	if name == "" {
		name = "libnumen_speech.so"
	}
	return filepath.Join(filepath.Dir(program), "..", "library", runtime.GOOS+"_"+runtime.GOARCH, name)
}
