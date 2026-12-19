package identity

import (
	"context"
	"crypto/subtle"
	"fmt"
	"strings"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

const showWordsReason = "show the recovery words of your identity"

// GetRecoveryWords returns the recovery words this device keeps until the backup of its identity is made.
type GetRecoveryWords struct {
	records records
	check   UserCheck
}

// NewGetRecoveryWords returns the use case that shows the kept recovery words.
func NewGetRecoveryWords(d Deps) *GetRecoveryWords {
	return &GetRecoveryWords{records: d.records, check: d.backup}
}

// Execute asks the check of the system first and then returns the 12 kept words. It returns identity.ErrNoIdentity
// without an identity, identity.ErrNoKeptWords when the backup is made, both without asking the check, and the
// error of the check when it did not pass.
func (u *GetRecoveryWords) Execute(ctx context.Context) ([]string, error) {
	words, err := readKeptWords(ctx, u.records)
	if err != nil {
		return nil, err
	}
	if err := u.check.CheckUser(ctx, showWordsReason); err != nil {
		return nil, err
	}
	return words.List(), nil
}

func readKeptWords(ctx context.Context, records records) (identitylib.RecoveryWords, error) {
	state, err := records.readState(ctx)
	if err != nil {
		return identitylib.RecoveryWords{}, err
	}
	if state.Record.Words == nil {
		return identitylib.RecoveryWords{}, identitydomain.ErrNoKeptWords
	}
	return *state.Record.Words, nil
}

// ConfirmRecoveryWords makes the backup of the identity once the person wrote three of its kept words right.
type ConfirmRecoveryWords struct {
	records records
	gate    CreateGate
	created wordsHold
}

// NewConfirmRecoveryWords returns the use case that checks three kept words and makes the backup.
func NewConfirmRecoveryWords(d Deps) *ConfirmRecoveryWords {
	return &ConfirmRecoveryWords{records: d.records, gate: d.records.gate, created: d.progress.created}
}

// Execute compares the answers with the kept words, case and spaces aside, and then deletes the words from memory and
// from the record with one SetKey: the backup is made. The answers are three words at different positions from 1 to 12
// (identity.ErrInvalidWords otherwise); a word that differs is identity.ErrWrongWord naming its position and no word.
// Without kept words it returns identity.ErrNoKeptWords. A refused answer or a failed write keeps the words.
func (u *ConfirmRecoveryWords) Execute(ctx context.Context, answers []identitydomain.WordAnswer) error {
	if err := checkAnswerPositions(answers); err != nil {
		return err
	}
	release, err := u.gate.acquire(ctx)
	if err != nil {
		return fmt.Errorf("wait for the write of the identity: %w", err)
	}
	defer release()
	state, err := u.records.readState(ctx)
	if err != nil {
		return err
	}
	if state.Record.Words == nil {
		return identitydomain.ErrNoKeptWords
	}
	words := state.Record.Words.List()
	for _, answer := range answers {
		written := strings.ToLower(strings.TrimSpace(answer.Word))
		if subtle.ConstantTimeCompare([]byte(written), []byte(words[answer.Position-1])) != 1 {
			return fmt.Errorf("%w: word %d", identitydomain.ErrWrongWord, answer.Position)
		}
	}
	record := state.Record
	record.Words = nil
	if err := u.records.writeRecord(ctx, record); err != nil {
		return err
	}
	u.created.drop()
	return nil
}

func checkAnswerPositions(answers []identitydomain.WordAnswer) error {
	if len(answers) != identitydomain.CheckedWordCount {
		return fmt.Errorf("%w: give %d words, not %d", identitydomain.ErrInvalidWords, identitydomain.CheckedWordCount, len(answers))
	}
	seen := make(map[int]bool, len(answers))
	for _, answer := range answers {
		if answer.Position < 1 || answer.Position > identitylib.WordCount || seen[answer.Position] {
			return fmt.Errorf("%w: give words at different positions from 1 to %d", identitydomain.ErrInvalidWords, identitylib.WordCount)
		}
		seen[answer.Position] = true
	}
	return nil
}

// WordsBackup is the backup of the recovery words this device keeps: their reading and the check of three of them.
type WordsBackup struct {
	get     *GetRecoveryWords
	confirm *ConfirmRecoveryWords
}

// NewWordsBackup returns the reading and the check of the kept recovery words over d.
func NewWordsBackup(d Deps) *WordsBackup {
	return &WordsBackup{get: NewGetRecoveryWords(d), confirm: NewConfirmRecoveryWords(d)}
}

// GetWords returns the kept recovery words after the check of the system, as GetRecoveryWords does.
func (b *WordsBackup) GetWords(ctx context.Context) ([]string, error) { return b.get.Execute(ctx) }

// ConfirmWords makes the backup when the words of answers are right, as ConfirmRecoveryWords does.
func (b *WordsBackup) ConfirmWords(ctx context.Context, answers []identitydomain.WordAnswer) error {
	return b.confirm.Execute(ctx, answers)
}
