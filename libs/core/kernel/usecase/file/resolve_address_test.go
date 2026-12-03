package file_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/port/pluginport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/file"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// clipStores is the store of each plugin, holding the files it is given by name.
type clipStores map[string]map[string]string

func (s clipStores) Open(_ domain.Vault, pluginID string) (pluginport.PluginStoreReader, error) {
	return clipStore{files: s[pluginID]}, nil
}

func (clipStores) DeleteFolder(context.Context, domain.Vault, string) error { return nil }

type clipStore struct {
	pluginport.PluginStoreReader
	files map[string]string
}

type clipBody struct{ *strings.Reader }

func (clipBody) Close() error { return nil }

func (s clipStore) Open(_ context.Context, name string) (io.ReadSeekCloser, int64, error) {
	content, ok := s.files[name]
	if !ok {
		return nil, 0, fs.ErrNotExist
	}
	return clipBody{strings.NewReader(content)}, int64(len(content)), nil
}

// locator names where each kind of file is loaded from, so a test sees which one the use case chose.
type locator struct{}

func (locator) GetMediaAddress(_ domain.Vault, stat domain.FileStat) string {
	return "vault:" + stat.Path
}

func (locator) GetPluginFileAddress(_ domain.Vault, address file.Address, size int64) string {
	return fmt.Sprintf("plugin:%s/%s:%d", address.PluginID, address.Path, size)
}

func newResolveAddress(t *testing.T) (*file.ResolveAddress, domain.Vault) {
	t.Helper()
	v := vaulttest.NewVault(t, map[string]string{"talks/river.mp3": "sound"})
	stores := clipStores{"org.example.links": {"river.mp4": "a clip"}}
	return file.NewResolveAddress(file.NewStatFile(vaultreader.Readers{}), file.NewOpenPluginFile(stores), nil, locator{}.GetMediaAddress, locator{}.GetPluginFileAddress), v
}

func TestResolveAddressFindsAFileOfTheVault(t *testing.T) {
	resolve, v := newResolveAddress(t)

	got, err := resolve.Execute(t.Context(), v, "talks/river.mp3")

	if err != nil || got.Src != "vault:talks/river.mp3" {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestResolveAddressFindsAFileOfAPluginStore(t *testing.T) {
	resolve, v := newResolveAddress(t)

	got, err := resolve.Execute(t.Context(), v, "plugin://org.example.links/river.mp4")

	if err != nil || got.Src != "plugin:org.example.links/river.mp4:6" {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestResolveAddressRejectsAMalformedAddressAndAMissingFile(t *testing.T) {
	resolve, v := newResolveAddress(t)

	if _, err := resolve.Execute(t.Context(), v, "plugin://org.example.links"); !errors.Is(err, file.ErrInvalidAddress) {
		t.Errorf("a malformed address: %v, want ErrInvalidAddress", err)
	}
	if _, err := resolve.Execute(t.Context(), v, "plugin://org.example.links/gone.mp4"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a missing plugin file: %v, want fs.ErrNotExist", err)
	}
}
