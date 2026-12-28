package synctest

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
)

const (
	// FirstVault is the vault of the first computer of a seeded account.
	FirstVault domain.VaultID = "Test"
	// SecondVault is the vault of the second computer of a seeded account.
	SecondVault domain.VaultID = "Copy"
	// ThirdVault is the vault of the third computer of a seeded account.
	ThirdVault = "Third"
)

type SeededAccount struct {
	Words  []string
	First  *Computer
	Second *Computer
	Third  *Computer
}

// SeedAccount makes the account of the label on the server: the first computer signs in and the server makes the account, then
// the second and the third computer join it as a person does, with the recovery words. The account has no plan.
func SeedAccount(t *testing.T, server *stacktest.Server, clock *stacktest.Clock, label string) *SeededAccount {
	t.Helper()
	words := stacktest.NewWordsFor(t, label)
	first := NewFirstComputer(t, server, clock, string(FirstVault), words)
	second := NewSecondComputer(t, server, clock, string(SecondVault), words, first)
	third := NewSecondComputer(t, server, clock, ThirdVault, words, first, second)
	return &SeededAccount{Words: words, First: first, Second: second, Third: third}
}
