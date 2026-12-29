package testsupport

import (
	"bytes"
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
)

// Folder keeps the files of the plugin by name. A set Err ends every call.
type Folder struct {
	Files map[string][]byte
	Err   error
}

func NewFolder() *Folder {
	return &Folder{Files: map[string][]byte{}, Err: nil}
}

func (f *Folder) Read(ctx context.Context, name string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if f.Err != nil {
		return nil, f.Err
	}
	content, isThere := f.Files[name]
	if !isThere {
		return nil, host.ErrNotExist
	}
	return bytes.Clone(content), nil
}

func (f *Folder) Delete(ctx context.Context, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if f.Err != nil {
		return f.Err
	}
	if _, isThere := f.Files[name]; !isThere {
		return host.ErrNotExist
	}
	delete(f.Files, name)
	return nil
}

func (f *Folder) Write(ctx context.Context, name string, content []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if f.Err != nil {
		return f.Err
	}
	f.Files[name] = bytes.Clone(content)
	return nil
}
