package hostclient

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/internal/testsupport"
)

func newFiles(spaces testsupport.Spaces) Files {
	return NewFiles(func(id domain.VaultID) VaultReader { return spaces.Get(id).NewReader() })
}

func TestReadFileReadsTheVaultNamed(t *testing.T) {
	chemistry := testsupport.NewSpace("Chemistry")
	chemistry.Vault.SetFile("assets/only-chemistry.wav", "chem bytes")
	files := newFiles(testsupport.NewSpaces(testsupport.NewSpace("Lectures"), chemistry))

	raw, err := files.ReadFile(t.Context(), "Chemistry", "assets/only-chemistry.wav")

	if err != nil || string(raw) != "chem bytes" {
		t.Fatalf("ReadFile in Chemistry = %q, %v", raw, err)
	}
}

func TestGetActiveVaultIDIsTheVaultTheHostShows(t *testing.T) {
	files := newFiles(testsupport.NewSpaces(testsupport.NewSpace("Lectures"), testsupport.NewSpace("Chemistry")))

	id, err := files.GetActiveVaultID(t.Context())

	if err != nil || id != "Lectures" {
		t.Fatalf("GetActiveVaultID = %q, %v, want Lectures", id, err)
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
