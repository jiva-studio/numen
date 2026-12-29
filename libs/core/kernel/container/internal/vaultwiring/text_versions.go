package vaultwiring

import (
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/derivedfile"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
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
	report   textversion.VaultReport
}

// TextVersionDeps are what the text versions are made over. Report receives a vault whose files of texts changed on
// this device; nil tells nobody.
type TextVersionDeps struct {
	Options     vaultconfig.Options
	Clock       Clock
	AbsentFiles vaultport.AbsentFiles
	Report      textversion.VaultReport
}

// NewTextVersions returns the text versions of the vaults of the index, which the plugins that are enabled may record.
func NewTextVersions(deps TextVersionDeps, plugins textversion.TextPlugins, db *Index) *TextVersions {
	texts := newTexts(deps, db, derivedfile.NewDecodedTexts(derivedfile.DefaultDecodedBudget))
	changes, report := textversion.NewChanges(texts), getTextReport(deps.Report)
	versions := textversion.NewVersions(texts, plugins, deps.Clock, changes, report)
	return &TextVersions{Versions: versions, Texts: texts, Changes: changes, report: report}
}

// newTexts reads every file a vault lists, whether or not the plugin that lists it can fetch it now: a text belongs
// to the content of a file of the vault, on this device or not.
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

// NewListingReport returns the report of the files a vault lists and does not hold: the window shows them, and the
// texts the vault has of them are read.
func NewListingReport(versions *TextVersions, show func(domain.VaultID, []string)) func(ctx context.Context, v domain.Vault, paths []string) {
	return func(ctx context.Context, v domain.Vault, paths []string) {
		show(v.ID, paths)
		if versions == nil {
			return
		}
		if err := versions.Changes.ReportFilesChanged(ctx, v, paths); err != nil {
			// The next pass over the vault reads the texts of the listed files too.
			return
		}
	}
}

// NewKeepTextFiles returns the keeping of the records of the texts of the vaults of the list up to date with their files.
func NewKeepTextFiles(versions *TextVersions, vaults vaultport.VaultList, clock Clock) *textversion.KeepFiles {
	return textversion.NewKeepFiles(vaults, textversion.NewReadFiles(versions.Texts, versions.Changes), clock)
}

// NewTextData returns the texts of a vault as data to delete.
func NewTextData(versions *TextVersions) *textversion.TextData {
	return textversion.NewTextData(versions.Texts, versions.Changes, versions.report)
}
