// Package report is what a pull tells the person about the files it did not apply.
package report

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/healthkey"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/unsaved"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

const (
	// KeyRollback is the health item of a revision from the server that is older than the head this device holds.
	KeyRollback = "rollback-detected"
	// KeyVersionJump is the prefix of the health item of a file whose revision has a version its history does not explain.
	KeyVersionJump = "version-jump"
	// KeyUnsaved is the prefix of the health item of files the host could not write.
	KeyUnsaved = unsaved.Key
	// KeyDownloadFailed is the prefix of the health item of files whose blob is missing or damaged on the server.
	KeyDownloadFailed = "download-failed"
)

// Report is the files one pull of a vault did not apply, by reason.
type Report struct {
	health     ports.Health
	vault      domain.VaultID
	rolledBack []string
	jumped     []string
	unsaved    []string
	failures   []error
}

// New returns the report of a pull that has skipped nothing.
func New(health ports.Health, vault domain.VaultID) *Report {
	return &Report{health: health, vault: vault, rolledBack: nil, jumped: nil, unsaved: nil, failures: nil}
}

// AddRollback adds a file whose revision is older than the head this device holds.
func (r *Report) AddRollback(name string) error {
	if err := note.CheckRoom(len(r.rolledBack)); err != nil {
		return err
	}
	r.rolledBack = append(r.rolledBack, name)
	return nil
}

// AddJump adds a file whose revision has a version its history does not explain.
func (r *Report) AddJump(name string) error {
	if err := note.CheckRoom(len(r.jumped)); err != nil {
		return err
	}
	if !slices.Contains(r.jumped, name) {
		r.jumped = append(r.jumped, name)
	}
	return nil
}

// CheckUnsavedRoom refuses another unsaved file when the list is full.
func (r *Report) CheckUnsavedRoom() error {
	return note.CheckRoom(len(r.unsaved))
}

// AddUnsaved adds a file the host did not write.
func (r *Report) AddUnsaved(path string) {
	if !slices.Contains(r.unsaved, path) {
		r.unsaved = append(r.unsaved, path)
	}
}

// AddFailure adds a file whose blob is missing or damaged on the server.
func (r *Report) AddFailure(err error) error {
	if err := note.CheckRoom(len(r.failures)); err != nil {
		return err
	}
	r.failures = append(r.failures, err)
	return nil
}

// ReportFailures shows the files whose blob is missing or damaged on the server, or clears the item. The pull holds
// its position before them, so each pass tries them again.
func (r *Report) ReportFailures(ctx context.Context) error {
	key := healthkey.Create(KeyDownloadFailed, string(r.vault))
	if len(r.failures) == 0 {
		return r.health.Clear(ctx, key)
	}
	detail := errors.Join(r.failures...).Error()
	if len(detail) > health.MaxDetailLength {
		detail = strings.ToValidUTF8(detail[:health.MaxDetailLength], "")
	}
	return r.health.Report(ctx, health.Item{
		Key: key, Severity: health.Error, Text: "Some files could not be downloaded from the sync server", Detail: detail, Action: nil,
	})
}

// ReportRollbacks shows the first file the server sent an older version of, or clears the item.
func (r *Report) ReportRollbacks(ctx context.Context) error {
	if len(r.rolledBack) == 0 {
		return r.health.Clear(ctx, KeyRollback)
	}
	return r.health.Report(ctx, health.Item{
		Key: KeyRollback, Severity: health.Error, Text: "The sync server sent an older version of a file", Detail: healthkey.TruncateText(r.rolledBack[0], health.MaxDetailLength), Action: nil,
	})
}

// ReportJumps shows the files whose version the history does not explain, or clears the item.
func (r *Report) ReportJumps(ctx context.Context) error {
	key := healthkey.Create(KeyVersionJump, string(r.vault))
	if len(r.jumped) == 0 {
		return r.health.Clear(ctx, key)
	}
	detail := strings.Join(r.jumped, ", ")
	if len(detail) > health.MaxDetailLength {
		detail = strings.ToValidUTF8(detail[:health.MaxDetailLength], "")
	}
	return r.health.Report(ctx, health.Item{
		Key: key, Severity: health.Error, Text: "The sync server sent a file with a version number its history does not explain, so it was not applied", Detail: detail, Action: nil,
	})
}

// ReportUnsaved shows the files the host did not write, or clears the item.
func (r *Report) ReportUnsaved(ctx context.Context) error {
	key := healthkey.Create(KeyUnsaved, string(r.vault))
	if len(r.unsaved) == 0 {
		return r.health.Clear(ctx, key)
	}
	return r.health.Report(ctx, health.Item{
		Key: key, Severity: health.Warning, Text: unsaved.GetText(len(r.unsaved)), Detail: unsaved.GetDetail(r.unsaved, health.MaxDetailLength), Action: nil,
	})
}
