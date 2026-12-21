package identity

import (
	"context"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
)

// NewIdentity is an identity made of new recovery words, and the words.
type NewIdentity struct {
	Identity identitydomain.Identity
	Words    []string
}

// CreateIdentityOfNewWords makes 12 new recovery words and keeps a new identity of them on this device, for a caller
// that shows the words once, after the identity is kept.
type CreateIdentityOfNewWords struct {
	words  *GenerateRecoveryWords
	create *CreateIdentity
}

// NewCreateIdentityOfNewWords returns the use case that creates the identity of this device of new words.
func NewCreateIdentityOfNewWords(d Deps) *CreateIdentityOfNewWords {
	return &CreateIdentityOfNewWords{words: NewGenerateRecoveryWords(d), create: NewCreateIdentity(d)}
}

// Execute makes the words and creates the identity as CreateIdentity does: ErrIdentityExists refuses it on a device
// that has one. The record keeps the words until the backup is made.
func (u *CreateIdentityOfNewWords) Execute(ctx context.Context) (NewIdentity, error) {
	words, err := u.words.Execute(ctx)
	if err != nil {
		return NewIdentity{}, err
	}
	created, err := u.create.Execute(ctx, words)
	if err != nil {
		return NewIdentity{}, err
	}
	return NewIdentity{Identity: created, Words: words}, nil
}
