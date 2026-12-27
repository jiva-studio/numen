package service

import (
	"errors"
	"os"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/usecase/document"
)

// TestMain makes the folder the pools of the tests keep the compiled PDFium in.
func TestMain(m *testing.M) {
	os.Exit(testsupport.Run(m))
}

func newTinySpace(t *testing.T, id domain.VaultID) *testsupport.Space {
	t.Helper()
	space := testsupport.NewSpace(id)
	space.Vault.SetFile("tiny.pdf", testsupport.ReadFixture(t, "tiny.pdf"))
	return space
}

func newReader(t *testing.T, spaces *testsupport.Spaces) *document.Reader {
	t.Helper()
	return document.NewReader(
		func(id domain.VaultID) host.FileReader { return spaces.Get(id).Vault },
		func(id domain.VaultID) document.LiveTexts { return spaces.Get(id).Texts },
		openPages(testsupport.NewWorkers(t)))
}

func codeOf(err error) server.ErrorCode {
	if failure, ok := errors.AsType[*server.APIError](err); ok {
		return failure.Code
	}
	return ""
}
