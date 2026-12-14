package catalog

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/rpcerror"
	"github.com/jiva-studio/numen/libs/plugin/catalog/catalog"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
)

// GetCatalogReport returns what the public registry publishes about a plugin besides its security. A
// plugin no source lists has an empty report.
func (h *Handler) GetCatalogReport(
	ctx context.Context, r *connect.Request[v1.GetCatalogReportRequest],
) (*connect.Response[v1.GetCatalogReportResponse], error) {
	entry, err := h.plugins.Get(ctx, r.Msg.GetId())
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, connect.NewError(connect.CodeCanceled, ctxErr)
	}
	if errors.Is(err, catalog.ErrNotFound) {
		return connect.NewResponse(&v1.GetCatalogReportResponse{Report: newWireReport(catalog.Report{})}), nil
	}
	if err != nil && len(catalog.FindSourceErrors(err)) == 0 {
		return nil, rpcerror.NewInternalError(err)
	}
	return connect.NewResponse(&v1.GetCatalogReportResponse{Report: newWireReport(entry.Report)}), nil
}

func newWireReport(report catalog.Report) *v1.CatalogReport {
	wire := &v1.CatalogReport{
		Releases: make([]*v1.CatalogRelease, 0, len(report.Releases)), Checks: make([]*v1.CatalogCheck, 0, len(report.Checks)),
		Quality: newWireQuality(report.Quality), Dependencies: newWireDependencies(report.Dependencies),
		Downloads: newWireDownloads(report.Downloads), Artifacts: newWireArtifacts(report.Artifacts),
	}
	for _, one := range report.Releases {
		wire.Releases = append(wire.Releases, &v1.CatalogRelease{Version: one.Version, Date: one.Date, Changes: one.Changes, Notes: one.Notes})
	}
	for _, one := range report.Checks {
		wire.Checks = append(wire.Checks, &v1.CatalogCheck{Id: one.ID, Status: string(one.Status), Detail: one.Detail})
	}
	return wire
}

func newWireQuality(quality *catalog.Quality) *v1.CatalogQuality {
	if quality == nil {
		return nil
	}
	wire := &v1.CatalogQuality{
		IsReportedByAuthor: quality.IsReportedByAuthor, Targets: make([]*v1.CatalogQualityTarget, 0, len(quality.Targets)),
		GoTests: checkedint.ClampInt32(quality.GoTests), TypescriptTests: checkedint.ClampInt32(quality.TypeScriptTests),
		Stories: checkedint.ClampInt32(quality.Stories),
	}
	for _, one := range quality.Targets {
		wire.Targets = append(wire.Targets, &v1.CatalogQualityTarget{Kind: string(one.Kind), MutationScore: one.MutationScore, Coverage: one.Coverage})
	}
	return wire
}

func newWireDependencies(dependencies *catalog.Dependencies) *v1.CatalogDependencies {
	if dependencies == nil {
		return nil
	}
	wire := &v1.CatalogDependencies{
		Packages:   make([]*v1.CatalogDependency, 0, len(dependencies.Packages)),
		IndirectGo: checkedint.ClampInt32(dependencies.IndirectGo), IndirectNpm: checkedint.ClampInt32(dependencies.IndirectNPM),
		Vulnerabilities: make([]*v1.CatalogVulnerability, 0, len(dependencies.Vulnerabilities)),
	}
	for _, one := range dependencies.Packages {
		wire.Packages = append(wire.Packages, &v1.CatalogDependency{Ecosystem: one.Ecosystem, Name: one.Name, Version: one.Version, License: one.License})
	}
	for _, one := range dependencies.Vulnerabilities {
		wire.Vulnerabilities = append(wire.Vulnerabilities, &v1.CatalogVulnerability{
			Id: one.ID, Url: one.URL, Summary: one.Summary, Ecosystem: one.Ecosystem, Name: one.Name, Version: one.Version,
		})
	}
	return wire
}

func newWireDownloads(downloads []catalog.Download) []*v1.CatalogDownload {
	wire := make([]*v1.CatalogDownload, 0, len(downloads))
	for _, one := range downloads {
		files := make([]*v1.CatalogDownloadFile, 0, len(one.Platforms))
		for _, file := range one.Platforms {
			files = append(files, &v1.CatalogDownloadFile{Platform: file.Platform, Size: file.Size, Sha256: file.SHA256})
		}
		wire = append(wire, &v1.CatalogDownload{Id: one.ID, Kind: one.Kind, Version: one.Version, Platforms: files})
	}
	return wire
}

func newWireArtifacts(artifacts []catalog.Artifact) []*v1.CatalogArtifact {
	wire := make([]*v1.CatalogArtifact, 0, len(artifacts))
	for _, one := range artifacts {
		wire = append(wire, &v1.CatalogArtifact{
			Name: one.Name, Platform: one.Platform, Arch: one.Arch, Size: one.Size, Sha256: one.SHA256, Url: one.URL,
		})
	}
	return wire
}
