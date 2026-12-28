package service

import (
	"net/http"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/api"
	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/internal/testsupport"
)

func TestGetHighlightsFailsForARangeThatIsNotOne(t *testing.T) {
	documents := NewDocumentServer(newReader(t, testsupport.NewSpaces(newTinySpace(t, "vault"))), func(string, error) {})

	_, err := documents.GetHighlights(t.Context(), api.GetHighlightsRequest{
		Path: "tiny.pdf", Ranges: []api.Range{{Start: 4, End: 4}},
	})

	if codeOf(err) != server.CodeInvalidArgument {
		t.Errorf("GetHighlights = %v, want invalid_argument", err)
	}
}

func TestTheStatusOfAVaultFailure(t *testing.T) {
	for err, want := range map[error]int{
		host.ErrNoVault:    http.StatusForbidden,
		host.ErrOutside:    http.StatusForbidden,
		host.ErrNotExist:   http.StatusNotFound,
		host.ErrFileAbsent: http.StatusPreconditionFailed,
	} {
		if got := getStatus(err); got != want {
			t.Errorf("getStatus(%v) = %d, want %d", err, got, want)
		}
	}
}
