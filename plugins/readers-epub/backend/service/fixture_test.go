package service

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/readers-epub/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/readers-epub/backend/usecase/texts"
)

func newTextSpace(t *testing.T) (*testsupport.Space, *texts.Writer) {
	t.Helper()
	space := testsupport.NewSpace("vault")
	space.Vault.SetFile("books/book.epub", testsupport.CreateImageEpub(t))
	spaces := testsupport.NewSpaces(space)
	writer := texts.NewWriter(
		func(id domain.VaultID) texts.Vault { return spaces.Get(id).Vault },
		func(id domain.VaultID) host.TextVersions { return spaces.Get(id).Texts },
		func(id domain.VaultID) host.StoreWriter { return spaces.Get(id).Folder },
		testsupport.NewQueue(), func(what string, err error) { t.Errorf("%s: %v", what, err) })
	t.Cleanup(writer.Close)
	return space, writer
}

func listPutPaths(space *testsupport.Space) []string {
	var paths []string
	for _, put := range space.Texts.ListPuts() {
		paths = append(paths, put.Path)
	}
	return paths
}
