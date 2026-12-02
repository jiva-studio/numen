package hostclient

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
)

func newFiles(lectures *hosttest.Vault) Files {
	return NewFiles(func(id domain.VaultID) VaultReader { return lectures.With(id) })
}

func TestReadFileReadsTheVaultNamed(t *testing.T) {
	lectures := hosttest.New("Lectures")
	chemistry := hosttest.New("Chemistry")
	lectures.LinkBeside(chemistry)
	chemistry.WriteFile("assets/only-chemistry.wav", "chem bytes")

	raw, err := newFiles(lectures).ReadFile(t.Context(), "Chemistry", "assets/only-chemistry.wav")

	if err != nil || string(raw) != "chem bytes" {
		t.Fatalf("ReadFile in Chemistry = %q, %v", raw, err)
	}
}

func TestGetActiveVaultIDIsTheVaultTheHostShows(t *testing.T) {
	lectures := hosttest.New("Lectures")

	id, err := newFiles(lectures).GetActiveVaultID(t.Context())

	if err != nil || id != lectures.Vault().ID {
		t.Fatalf("GetActiveVaultID = %q, %v, want %q", id, err, lectures.Vault().ID)
	}
}

func TestOpenWiresAllHostClients(t *testing.T) {
	hosted := Open(hostcall.Endpoint{BaseURL: "http://127.0.0.1:1", Token: "tok"})
	if hosted.GetVault == nil || hosted.GetVault("v1") == nil {
		t.Error("GetVault returned nil")
	}
	if hosted.Store == nil || hosted.Store("v1") == nil {
		t.Error("Store returned nil")
	}
	if hosted.GetTexts == nil || hosted.GetTexts("v1") == nil {
		t.Error("GetTexts returned nil")
	}
	if hosted.Queue == nil {
		t.Error("Queue is nil")
	}
	if hosted.FetchDependency == nil {
		t.Error("FetchDependency is nil")
	}
}
