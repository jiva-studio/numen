package vaultwiring

import (
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/derivedfile"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/datafiles"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/file"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/textversion"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vaultabsent"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// TextVersions is what the application does with the text versions of the files of the vaults: recording
// them, reading them, and reporting that they changed. The three work the same stores.
type TextVersions struct {
	Versions *textversion.Versions
	Texts    *textversion.Texts
	Changes  *textversion.Changes
}

// TextVersionDeps are what the text versions are made over. Report receives a vault whose files of texts changed on
// this device, and may be nil.
type TextVersionDeps struct {
	Options     vaultconfig.Options
	Clock       Clock
	AbsentFiles vaultport.AbsentFiles
	Report      textversion.VaultReport
}

// NewTextVersions returns the text versions of the vaults of the index, which the plugins that are enabled may record.
func NewTextVersions(deps TextVersionDeps, plugins textversion.TextPlugins, db *Index) *TextVersions {
	texts := newTexts(deps, db, derivedfile.NewDecodedTexts(derivedfile.DefaultDecodedBudget))
	changes := textversion.NewChanges(texts, getTextReport(deps.Report))
	return &TextVersions{Versions: textversion.NewVersions(texts, plugins, deps.Clock, changes), Texts: texts, Changes: changes}
}

// NewDeleteLostTexts returns the deletion of the texts whose files were deleted, or nil for a device without text versions.
func NewDeleteLostTexts(c Parts, db *Index, plugins textversion.InstalledPlugins) func(context.Context, domain.Vault) error {
	if c.TextVersions == nil {
		return nil
	}
	return newLostTexts(c, db, plugins).Execute
}

// NewCompleteListReport returns the report of a vault whose files are known, or nil for a device without text versions.
// wake asks for a pass over the texts of the vault.
func NewCompleteListReport(c Parts, db *Index, plugins textversion.InstalledPlugins, wake textversion.VaultReport) func(context.Context, domain.Vault) {
	if c.TextVersions == nil {
		return nil
	}
	return textversion.NewCompleteListReport(newLostTexts(c, db, plugins), wake).Report
}

// NewRemoveFileList returns the removal of the files a plugin lists of a vault, which takes them out of the index. report
// receives their paths, and wake asks for a pass over the texts of the vault.
func NewRemoveFileList(
	c Parts, db *Index, plugins textversion.InstalledPlugins, report func(domain.VaultID, []string), wake textversion.VaultReport,
) *file.RemoveFileList {
	refresh := func() indexing.Refresher { return CreateRefresh(c, db, db.Notes().Repository()) }
	return file.NewRemoveFileList(file.RemoveFileListDeps{
		Lists: db.Vaults().AbsentFiles(), Index: indexing.NewUpdateIndex(refresh).Execute,
		ReportFiles: report, ReportComplete: textversion.NewCompleteListReport(newLostTexts(c, db, plugins), wake).Report,
	})
}

func newLostTexts(c Parts, db *Index, plugins textversion.InstalledPlugins) *textversion.DeleteLostTexts {
	files := db.Vaults().AbsentFiles()
	return textversion.NewDeleteLostTexts(textversion.LostTextDeps{
		Texts: c.TextVersions.Texts, Moves: c.Writers, Files: textversion.NewFileLists(plugins, files, files),
		Clock: c.Clock, Report: c.TextVersions.Changes.ReportTextFiles,
	})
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
	return textversion.NewKeepFiles(vaults, textversion.NewReadFiles(versions.Texts, versions.Changes), clock)
}

// NewTextArrival returns what records a file of a text as soon as it came, or nil for a device without text versions.
func NewTextArrival(versions *TextVersions) datafiles.Arrival {
	if versions == nil {
		return nil
	}
	return textversion.NewReadFiles(versions.Texts, versions.Changes).ReadArrived
}

// NewTextData returns the texts of a vault as data to delete.
func NewTextData(versions *TextVersions) *textversion.TextData {
	return textversion.NewTextData(versions.Texts, versions.Changes)
}
