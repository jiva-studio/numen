package share

import (
	"context"
	"encoding/hex"
	"errors"
	"io"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	domainshare "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

const (
	idSize  = 16
	keySize = 32
)

// Reader reads the shares of a vault from their logs.
type Reader interface {
	Execute(ctx context.Context, id domain.VaultID) ([]domainshare.Root, error)
	GetRoot(ctx context.Context, id domain.VaultID, folder string, missing error) (domainshare.Root, error)
	GetRemote(ctx context.Context, id domain.VaultID) ([]byte, error)
	ReadVaults(ctx context.Context, ids []domain.VaultID) (map[domain.VaultID][]domainshare.Root, error)
}

// LogWriter signs the entries of the log of a share and appends them.
type LogWriter interface {
	Change(ctx context.Context, at domainshare.FolderRef, build func(root domainshare.Root) (domainshare.LogDraft, error)) (domainshare.Root, error)
	Sign(ctx context.Context, vault domain.VaultID, id []byte, version uint64, prev [32]byte, d domainshare.LogDraft) (*domainshare.LogEntry, error)
	Append(ctx context.Context, entry *domainshare.LogEntry, seals []*domainshare.MemberSeal, readerRevokes uint64) error
}

// Rotation makes the entry that starts the next epoch of a share.
type Rotation interface {
	Prepare(ctx context.Context, root domainshare.Root, subject []byte) (domainshare.LogDraft, error)
}

// Rewrap commits the share revisions of the files under the folder of a share.
type Rewrap interface {
	Execute(ctx context.Context, id domain.VaultID, root domainshare.Root) error
}

// Deps are what the use cases of sharing need: the parts that read the shares, append to their logs, rotate their
// keys and rewrap their files, and the stores and sources they use themselves.
type Deps struct {
	Reader   Reader
	Writer   LogWriter
	Rotation Rotation
	Rewrap   Rewrap
	Format   domainshare.LogFormat
	States   ports.ShareStates
	Identity ports.Identity
	Locker   ports.VaultLocker
	Random   io.Reader
}

func setPhase(ctx context.Context, states ports.ShareStates, id domain.VaultID, shareID []byte, phase domainshare.Phase) error {
	kept, err := readOtherPhases(ctx, states, id, shareID)
	if err != nil {
		return err
	}
	return states.WriteShareStates(ctx, id, append(kept, domainshare.Progress{ShareRootID: hex.EncodeToString(shareID), Phase: phase}))
}

func dropPhase(ctx context.Context, states ports.ShareStates, id domain.VaultID, shareID []byte) error {
	kept, err := readOtherPhases(ctx, states, id, shareID)
	if err != nil {
		return err
	}
	return states.WriteShareStates(ctx, id, kept)
}

func readOtherPhases(ctx context.Context, states ports.ShareStates, id domain.VaultID, shareID []byte) ([]domainshare.Progress, error) {
	stored, err := states.ReadShareStates(ctx, id)
	if err != nil {
		return nil, err
	}
	key := hex.EncodeToString(shareID)
	kept := make([]domainshare.Progress, 0, len(stored)+1)
	for _, one := range stored {
		if one.ShareRootID != key {
			kept = append(kept, one)
		}
	}
	return kept, nil
}

// Overview is the sharing of one folder as the owner lists it.
type Overview struct {
	State   string
	Readers []domainshare.Reader
}

// GetShare reads the sharing of a folder.
type GetShare struct{ read Reader }

// NewGetShare returns the use case over the dependencies.
func NewGetShare(deps Deps) *GetShare { return &GetShare{read: deps.Reader} }

// Execute returns the state of the folder and its readers, the removed ones too.
func (u *GetShare) Execute(ctx context.Context, id domain.VaultID, folder string) (Overview, error) {
	root, err := u.read.GetRoot(ctx, id, folder, domainshare.ErrNotShared)
	if errors.Is(err, domainshare.ErrNotShared) {
		return Overview{State: domainshare.StateNotShared, Readers: nil}, nil
	}
	if err != nil {
		return Overview{}, err
	}
	return Overview{State: root.GetState(), Readers: root.Readers}, nil
}
