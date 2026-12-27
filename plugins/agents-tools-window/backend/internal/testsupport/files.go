package testsupport

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

// Files reads the text of a vault by path. A path with no text returns ErrNotExist, and Err ends every read. The
// other calls of the reader are not implemented.
type Files struct {
	host.FileReader
	Texts map[string]string
	Err   error
}

func (f Files) Read(_ context.Context, path string) ([]byte, domain.FileStat, error) {
	if f.Err != nil {
		return nil, domain.FileStat{}, f.Err
	}
	text, isThere := f.Texts[path]
	if !isThere {
		return nil, domain.FileStat{}, host.ErrNotExist
	}
	return []byte(text), domain.FileStat{}, nil
}
