package vaultwiring

import (
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/derivedfile"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/datafiles"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/textversion"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vaultabsent"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// TextVersions is what the application does with the text versions of the files of the vaults: recording
// them, reading them, reporting that they changed, deleting those of deleted files and following the files of the texts.
// All work the same stores.
type TextVersions struct {
	Versions *textversion.Versions
	Texts    *textversion.Texts
	Changes  *textversion.Changes
	Lost     *textversion.DeleteLostTexts
	Files    *textversion.ReadFiles
}

// TextVersionDeps are what the text versions are made over. Report receives a vault whose files of texts changed on
// this device, and may be nil. Locks holds back the moves of the vaults.
type TextVersionDeps struct {
	Options     vaultconfig.Options
	Clock       Clock
	Locks       *vaultwriter.Locks
	AbsentFiles vaultport.AbsentFiles
	Report      textversion.VaultReport
}

// TextPlugins are the plugins of the installation: which of them may record text versions, and which list files.
type TextPlugins interface {
	textversion.TextPlugins
	textversion.InstalledPlugins
}

// NewTextVersions returns the text versions of the vaults of the index, which the plugins that are enabled may record.
func NewTextVersions(deps TextVersionDeps, plugins TextPlugins, db *Index) *TextVersions {
	texts := newTexts(deps, db, derivedfile.NewDecodedTexts(derivedfile.DefaultDecodedBudget))
	changes := textversion.NewChanges(texts, getTextReport(deps.Report))
	return &TextVersions{
		Versions: textversion.NewVersions(texts, plugins, deps.Clock, changes), Texts: texts, Changes: changes,
		Files: textversion.NewReadFiles(texts, changes),
		Lost: textversion.NewDeleteLostTexts(textversion.LostTextDeps{
			Texts: texts, Moves: vaultwriter.VaultWriters{Options: deps.Options, Locks: deps.Locks}, Plugins: plugins,
			Absent: db.Vaults().AbsentFiles(), Clock: deps.Clock, Report: changes.ReportTextFiles,
		}),
	}
}

func newTexts(deps TextVersionDeps, db *Index, decoded *derivedfile.DecodedTexts) *textversion.Texts {
	readers := vaultabsent.Wrap(vaultreader.Readers{Options: deps.Options}, deps.AbsentFiles, nil)
	return textversion.NewTexts(db.Versions, derivedfile.TextStores{Options: deps.Options, Decoded: decoded}, readers, deps.Clock)
}

func getTextReport(report textversion.VaultReport) textversion.VaultReport {
	if report == nil {
		return func(domain.VaultID) {}
	}
	return report
}

// NewListingReport returns the report of the files a vault lists and does not hold.
func NewListingReport(versions *TextVersions, show func(domain.VaultID, []string)) func(ctx context.Context, v domain.Vault, paths []string) {
	if versions == nil {
		return func(_ context.Context, v domain.Vault, paths []string) { show(v.ID, paths) }
	}
	return textversion.NewListedFiles(versions.Changes, show).Report
}

// NewKeepTextFiles returns the keeping of the records of the texts of the vaults of the list up to date with their files.
func NewKeepTextFiles(versions *TextVersions, vaults vaultport.VaultList, clock Clock) *textversion.KeepFiles {
	return textversion.NewKeepFiles(vaults, versions.Files, clock)
}

// NewTextArrival returns what records a file of a text as soon as it came, or nil for a device without text versions.
func NewTextArrival(versions *TextVersions) datafiles.Arrival {
	if versions == nil {
		return nil
	}
	return versions.Files.ReadArrived
}

// NewTextData returns the texts of a vault as data to delete.
func NewTextData(versions *TextVersions) *textversion.TextData {
	return textversion.NewTextData(versions.Texts, versions.Changes)
}
