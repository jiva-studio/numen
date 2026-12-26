package vault

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
)

// stranger is an authority that knows no token.
type stranger struct{}

func (stranger) Authenticate(string) (string, error) { return "", errors.New("unknown token") }

func (stranger) IsTakingFile(string, string, []domain.NoteType) bool { return false }

func (stranger) IsVaultProvider(string) bool { return true }

// author is the caller, its declaration of vault.provider and the run a request reached the host with.
type author struct {
	caller          string
	run             string
	isVaultProvider bool
}

func sendWrite(t *testing.T, auth Authority, run string) author {
	t.Helper()
	var found author
	procedure := numenv1connect.HostFileServiceWriteFileProcedure
	mux := http.NewServeMux()
	mux.Handle(procedure, connect.NewUnaryHandler(procedure,
		func(ctx context.Context, _ *connect.Request[v1.WriteFileRequest]) (*connect.Response[v1.WriteFileResponse], error) {
			found = author{
				caller: vaultdomain.GetCaller(ctx), run: vaultdomain.GetChangeSet(ctx), isVaultProvider: vaultdomain.IsVaultProvider(ctx),
			}
			return connect.NewResponse(&v1.WriteFileResponse{}), nil
		}, getCallerOption(auth)))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	client := connect.NewClient[v1.WriteFileRequest, v1.WriteFileResponse](server.Client(), server.URL+procedure)
	req := connect.NewRequest(&v1.WriteFileRequest{Path: "Heat.md", Content: []byte("# Heat\n")})
	req.Header().Set("Authorization", "Bearer tok")
	if run != "" {
		req.Header().Set("Numen-Change-Set", run)
	}
	if _, err := client.CallUnary(t.Context(), req); err != nil {
		t.Fatal(err)
	}
	return found
}

func TestAPluginWriteCarriesTheCallerAndTheRunOfItsRequest(t *testing.T) {
	got := sendWrite(t, holder{id: "md.numen.agents.tools.vault"}, "01JRUNHEAT0000000000000000")

	if got != (author{caller: "md.numen.agents.tools.vault", run: "01JRUNHEAT0000000000000000"}) {
		t.Errorf("the write reached the core as %+v", got)
	}
}

func TestAPluginWriteWithoutARunCarriesOnlyTheCaller(t *testing.T) {
	got := sendWrite(t, holder{id: "md.numen.agents.tools.vault"}, "")

	if got != (author{caller: "md.numen.agents.tools.vault"}) {
		t.Errorf("the write reached the core as %+v", got)
	}
}

func TestARunFromAnUnknownCallerIsNotTaken(t *testing.T) {
	got := sendWrite(t, stranger{}, "01JRUNHEAT0000000000000000")

	if got != (author{}) {
		t.Errorf("a request without a known token reached the core as %+v", got)
	}
}

func TestAWriteOfAVaultProviderCarriesItsDeclaration(t *testing.T) {
	got := sendWrite(t, holder{id: "org.example.mirror", isVaultProvider: true}, "")

	if got != (author{caller: "org.example.mirror", isVaultProvider: true}) {
		t.Errorf("the write of a plugin that declares vault.provider reached the core as %+v", got)
	}
}

func TestAWriteOfAnotherPluginCarriesNoDeclaration(t *testing.T) {
	got := sendWrite(t, holder{id: "md.numen.agents.tools.vault"}, "")

	if got.isVaultProvider {
		t.Errorf("the write of a plugin that does not declare vault.provider reached the core as %+v", got)
	}
}
