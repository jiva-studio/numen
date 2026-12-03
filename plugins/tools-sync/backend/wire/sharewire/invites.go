package sharewire

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/receive"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/share"
)

// FolderSharer is the sharing of folders over the use cases of sharing.
type FolderSharer struct {
	get   *share.GetShare
	add   *share.ShareFolder
	links ports.Links
}

// NewFolderSharer returns the sharing over the use cases and the links that name the vaults.
func NewFolderSharer(get *share.GetShare, shareFolder *share.ShareFolder, links ports.Links) *FolderSharer {
	return &FolderSharer{get: get, add: shareFolder, links: links}
}

// CheckShareable refuses a folder that may not be shared.
func (s *FolderSharer) CheckShareable(ctx context.Context, id domain.VaultID, folder string) error {
	_, err := s.get.Execute(ctx, id, folder)
	return err
}

// ShareWithReader shares the folder when it is not shared yet, adds the reader of the code, and returns the text of the
// invitation.
func (s *FolderSharer) ShareWithReader(ctx context.Context, id domain.VaultID, folder, code, label string) (string, error) {
	invited, err := s.add.Execute(ctx, share.AddReaderInput{
		VaultID: id, Folder: folder, Code: code, Label: label, IsConfirmed: false,
	})
	return invited.Text, err
}

// InvitationReceiver is the receiving of folders over the use cases of receiving.
type InvitationReceiver struct {
	read   *receive.ReadInvitation
	accept *receive.AcceptInvitation
}

// NewInvitationReceiver returns the receiving over the use cases.
func NewInvitationReceiver(read *receive.ReadInvitation, accept *receive.AcceptInvitation) *InvitationReceiver {
	return &InvitationReceiver{read: read, accept: accept}
}

// GetInvitationOwner verifies the invitation, stores nothing, and returns the fingerprint of the account that shares.
func (r *InvitationReceiver) GetInvitationOwner(ctx context.Context, text string) (string, error) {
	preview, err := r.read.Execute(ctx, text)
	return preview.OwnerFingerprint, err
}

// AcceptInvitation receives the folder the invitation names.
func (r *InvitationReceiver) AcceptInvitation(ctx context.Context, text string) error {
	_, err := r.accept.Execute(ctx, text)
	return err
}

// GetVaultName returns the name of the vault as the synced vault keeps it.
func (s *FolderSharer) GetVaultName(ctx context.Context, id domain.VaultID) (string, error) {
	link, err := s.links.ReadLink(ctx, id)
	return link.CatalogName, err
}
