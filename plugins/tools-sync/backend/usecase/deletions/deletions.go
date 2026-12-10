// Package deletions pauses the sync before it sends or applies the removal of many files, and carries out the
// answer of the person.
package deletions

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/healthkey"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// ApprovalLifetime is how long an answer to a pause stays valid.
const ApprovalLifetime = 24 * time.Hour

const healthKeyPrefix = "deletions-paused"

// GetHealthKey returns the key of the health item of the removals of one vault that wait for an answer.
func GetHealthKey(id domain.VaultID) string { return healthkey.Create(healthKeyPrefix, string(id)) }

// ErrNothingPending is what an answer gets for a vault whose removals are not paused.
var ErrNothingPending = errors.New("no removals are paused")

// ErrPauseChanged is what an answer gets when the pause it was given for is no longer the one that waits: it was
// answered already or another pause took its place. The person is asked again.
var ErrPauseChanged = errors.New("the paused removals changed, look at them again")

// Clock reads the time.
type Clock interface {
	Now() time.Time
}

// Vaults lists the vaults of the installation, whose names the item of a pause reads.
type Vaults interface {
	GetVaults(ctx context.Context) ([]domain.Vault, error)
}

// Deps are what the use cases need. Vaults is optional: without it the item of a pause names no vault.
type Deps struct {
	Pending ports.PausedStore
	Health  ports.Health
	Clock   Clock
	Vaults  Vaults
}

// GuardDeletions decides whether a pass may remove files.
type GuardDeletions struct{ deps Deps }

// NewGuardDeletions returns the use case over the dependencies.
func NewGuardDeletions(deps Deps) *GuardDeletions { return &GuardDeletions{deps: deps} }

// Execute returns Pause, and keeps the state until it is answered, when the candidates are at least
// note.MassDeleteMinFiles and more than note.MassDeleteRatio percent of the tracked files. An answered pause stays
// kept until a pass of its direction has no removals left: until then it returns Keep or Go for the answer while every
// candidate is a file of the pause and the answer is not older than ApprovalLifetime, and asks again when some of the
// files of the pause are among candidates it does not cover. An answered pause of the other direction is not replaced.
func (u *GuardDeletions) Execute(ctx context.Context, in transfer.GuardInput) (transfer.Verdict, error) {
	pending, err := u.deps.Pending.ReadPending(ctx, in.Vault)
	if err != nil {
		return 0, fmt.Errorf("read the pending removals: %w", err)
	}
	switch {
	case pending == nil:
	case pending.Answer == nil:
		return transfer.Pause, nil
	case pending.Direction == in.Direction:
		return u.useAnswer(ctx, in, *pending)
	case isMass(in):
		return transfer.Pause, nil
	default:
		return transfer.Go, nil
	}
	if !isMass(in) {
		return transfer.Go, nil
	}
	return u.pause(ctx, in)
}

func (u *GuardDeletions) useAnswer(ctx context.Context, in transfer.GuardInput, paused transfer.PausedRemovals) (transfer.Verdict, error) {
	if !slices.ContainsFunc(in.Candidates, func(candidate transfer.Removal) bool { return isShown(paused, candidate) }) {
		if err := u.deps.Pending.DeletePending(ctx, in.Vault); err != nil {
			return 0, fmt.Errorf("clear the answered removals: %w", err)
		}
		if !isMass(in) {
			return transfer.Go, nil
		}
		return u.pause(ctx, in)
	}
	isCovered := !slices.ContainsFunc(in.Candidates, func(candidate transfer.Removal) bool { return !isShown(paused, candidate) })
	if !isCovered || u.deps.Clock.Now().Sub(paused.Answer.GivenAt) > ApprovalLifetime {
		return u.pause(ctx, in)
	}
	if paused.Answer.Choice == transfer.ChoiceKeep {
		return transfer.Keep, nil
	}
	return transfer.Go, nil
}

func (u *GuardDeletions) pause(ctx context.Context, in transfer.GuardInput) (transfer.Verdict, error) {
	now := u.deps.Clock.Now()
	state := transfer.PausedRemovals{
		ID: createPauseID(in.Direction, in.Candidates, now), Direction: in.Direction, Files: in.Candidates, Tracked: in.Tracked, CreatedAt: now, Answer: nil,
	}
	if err := u.deps.Pending.WritePending(ctx, in.Vault, state); err != nil {
		return 0, fmt.Errorf("keep the pending removals: %w", err)
	}
	text := getPauseText(state, u.getVaultName(ctx, in.Vault))
	item := health.Item{Key: GetHealthKey(in.Vault), Severity: health.Error, Text: text, Detail: "", Action: health.OpenSettings("")}
	if err := u.deps.Health.Report(ctx, item); err != nil {
		return 0, fmt.Errorf("report the paused removals: %w", err)
	}
	return transfer.Pause, nil
}

func isMass(in transfer.GuardInput) bool {
	count := len(in.Candidates)
	return count >= note.MassDeleteMinFiles && count*100 > note.MassDeleteRatio*in.Tracked
}

func (u *GuardDeletions) getVaultName(ctx context.Context, id domain.VaultID) string {
	if u.deps.Vaults == nil {
		return ""
	}
	vaults, err := u.deps.Vaults.GetVaults(ctx)
	if err != nil {
		return ""
	}
	for _, one := range vaults {
		if one.ID == id {
			return one.Name
		}
	}
	return ""
}

func getPauseText(state transfer.PausedRemovals, vaultName string) string {
	text := formatPauseText(state, vaultName)
	over := utf8.RuneCountInString(text) - health.MaxTextLength
	if over <= 0 {
		return text
	}
	name := []rune(vaultName)
	kept := len(name) - over - 1
	if kept < 1 {
		return formatPauseText(state, "")
	}
	return formatPauseText(state, string(name[:kept])+"…")
}

func formatPauseText(state transfer.PausedRemovals, vaultName string) string {
	subject := "Sync"
	if vaultName != "" {
		subject = fmt.Sprintf("Sync of «%s»", vaultName)
	}
	if state.Direction == transfer.DirectionApply {
		return fmt.Sprintf("%s is paused: %d of %d files were removed on another computer", subject, len(state.Files), state.Tracked)
	}
	return fmt.Sprintf("%s is paused: %d of %d files are removed", subject, len(state.Files), state.Tracked)
}

func isShown(paused transfer.PausedRemovals, candidate transfer.Removal) bool {
	return slices.ContainsFunc(paused.Files, func(shown transfer.Removal) bool { return isSameRemoval(shown, candidate) })
}

func isSameRemoval(a, b transfer.Removal) bool {
	return bytes.Equal(a.FileID, b.FileID) && a.Path == b.Path && a.BaseHash == b.BaseHash && bytes.Equal(a.RevID, b.RevID)
}

func createPauseID(direction transfer.Direction, files []transfer.Removal, at time.Time) string {
	digest := sha256.New()
	write := func(part []byte) {
		digest.Write(binary.BigEndian.AppendUint64(nil, uint64(len(part))))
		digest.Write(part)
	}
	write([]byte(direction))
	write([]byte(at.UTC().Format(time.RFC3339Nano)))
	for _, one := range files {
		write(one.FileID)
		write([]byte(one.Path))
		write([]byte(one.BaseHash))
		write(one.RevID)
	}
	return hex.EncodeToString(digest.Sum(nil)[:16])
}

// ResolveDeletions carries out the answer of the person for one vault.
type ResolveDeletions struct{ deps Deps }

// NewResolveDeletions returns the use case over the dependencies.
func NewResolveDeletions(deps Deps) *ResolveDeletions { return &ResolveDeletions{deps: deps} }

// Execute keeps the answer with the pause it was given for, in one write, clears the health item and returns the
// state the answer was for. It returns ErrPauseChanged, and keeps nothing, when pauseID is not the pause that waits.
func (u *ResolveDeletions) Execute(ctx context.Context, id domain.VaultID, pauseID string, choice transfer.Choice) (transfer.PausedRemovals, error) {
	if choice != transfer.ChoiceRemove && choice != transfer.ChoiceKeep {
		return transfer.PausedRemovals{}, fmt.Errorf("the choice %q is not known", choice)
	}
	pending, err := u.deps.Pending.ReadPending(ctx, id)
	if err != nil {
		return transfer.PausedRemovals{}, fmt.Errorf("read the pending removals: %w", err)
	}
	if pending == nil {
		return transfer.PausedRemovals{}, ErrNothingPending
	}
	if pending.ID != pauseID || pending.Answer != nil {
		return transfer.PausedRemovals{}, ErrPauseChanged
	}
	answered := *pending
	answered.Answer = &transfer.Answer{Choice: choice, GivenAt: u.deps.Clock.Now()}
	if err := u.deps.Pending.WritePending(ctx, id, answered); err != nil {
		return transfer.PausedRemovals{}, fmt.Errorf("keep the answer to the paused removals: %w", err)
	}
	if err := u.deps.Health.Clear(ctx, GetHealthKey(id)); err != nil {
		return transfer.PausedRemovals{}, fmt.Errorf("clear the health item: %w", err)
	}
	return answered, nil
}
