package identity_test

import (
	"errors"
	"testing"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/identity"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

func TestCreateIdentityOfNewWords_KeepsTheIdentityOfTheWordsItReturns(t *testing.T) {
	t.Parallel()
	deps := identity.NewDeps(newFakeKeyStore(), fakeNames{name: "Build server"}, testsupport.NewClockAt(getNow()), testsupport.GetMachineEntropy()).
		WithChains(&fakeChainStore{})

	made, err := identity.NewCreateIdentityOfNewWords(deps).Execute(t.Context())
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if _, err := identitylib.ParseRecoveryWords(made.Words); err != nil {
		t.Fatalf("the words are no recovery words: %v", err)
	}
	kept, err := identity.NewGetIdentity(deps).Execute(t.Context())
	if err != nil {
		t.Fatalf("GetIdentity() error = %v", err)
	}
	if kept != made.Identity || kept.DeviceName != "Build server" {
		t.Errorf("kept %+v, made %+v", kept, made.Identity)
	}
}

func TestCreateIdentityOfNewWords_FailsOnADeviceThatHasAnIdentity(t *testing.T) {
	t.Parallel()
	deps := identity.NewDeps(newFakeKeyStore(), fakeNames{name: "Build server"}, testsupport.NewClockAt(getNow()), testsupport.GetMachineEntropy()).
		WithChains(&fakeChainStore{})
	create := identity.NewCreateIdentityOfNewWords(deps)
	if _, err := create.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := create.Execute(t.Context()); !errors.Is(err, identitydomain.ErrIdentityExists) {
		t.Fatalf("second Execute() error = %v, want ErrIdentityExists", err)
	}
}
