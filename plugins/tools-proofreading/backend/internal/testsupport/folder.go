// Package testsupport holds the stubs of the host the tests of the plugin are built with. Like every call to the
// host, a call with a canceled context returns the error of the context.
package testsupport

import (
	"bytes"
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
)

// Folder keeps the files the plugin writes, by name. Err ends every write. The other calls of the store are not
// implemented.
type Folder struct {
	host.StoreWriter
	Files map[string][]byte
	Err   error
}

func NewFolder() *Folder {
	return &Folder{StoreWriter: nil, Files: map[string][]byte{}, Err: nil}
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
