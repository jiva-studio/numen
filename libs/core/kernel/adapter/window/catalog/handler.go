// Package catalog answers a window's CatalogService: the plugins the application has, the ones
// it could have, and the plugin that provides a kind of tab.
package catalog

import (
	"context"
	"errors"
	"os"
	"strconv"
	"time"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/pageserve"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/rpcerror"
	"github.com/jiva-studio/numen/libs/plugin/catalog/catalog"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
)

// Catalog is the plugins the application lists and finds.
type Catalog interface {
	List(ctx context.Context) (catalog.EntryList, error)
	Get(ctx context.Context, id string) (catalog.Entry, error)
	FindByTabKind(ctx context.Context, kind string) (catalog.Entry, error)
}

// InstalledPlugins lists the installed plugins, enabled or not.
type InstalledPlugins func() []manifest.DiscoveredPlugin

// Handler answers CatalogService over a catalog and the installed plugins.
type Handler struct {
	plugins     Catalog
	installed   InstalledPlugins
	handleError func(error)
}

// NewHandler returns the handler over the catalog and the installed plugins. An installation with no plugin
// folders passes a list that is empty. handleError receives why a source could not be read in full.
func NewHandler(plugins Catalog, installed InstalledPlugins, handleError func(error)) *Handler {
	return &Handler{plugins: plugins, installed: installed, handleError: handleError}
}

// readmeName is the file of a plugin's folder that describes the plugin.
const readmeName = "README.md"

// GetCatalogReadme returns the README.md of an installed plugin. A plugin with no folder, or whose folder holds
// no README.md, has an empty text; no plugin is started.
func (h *Handler) GetCatalogReadme(
	ctx context.Context, r *connect.Request[v1.GetCatalogReadmeRequest],
) (*connect.Response[v1.GetCatalogReadmeResponse], error) {
	dir, isInstalled := h.getPluginDir(r.Msg.GetId())
	if !isInstalled {
		return connect.NewResponse(&v1.GetCatalogReadmeResponse{}), nil
	}
	text, err := pageserve.ReadPluginFile(ctx, dir, readmeName)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, connect.NewError(connect.CodeCanceled, ctxErr)
	}
	if errors.Is(err, os.ErrNotExist) {
		return connect.NewResponse(&v1.GetCatalogReadmeResponse{}), nil
	}
	if err != nil {
		return nil, rpcerror.NewInternalError(err)
	}
	return connect.NewResponse(&v1.GetCatalogReadmeResponse{Text: string(text)}), nil
}

// auditPageSize is the number of audits of a page whose size is not given, and maxAuditPageSize the most.
const (
	auditPageSize    = 20
	maxAuditPageSize = 100
)

// errAuditPageToken refuses a token that is not a number, is below 1 or lies past the last audit.
var errAuditPageToken = errors.New("the page token of the audits is not one a page gave")

// ListCatalogAudits returns a page of the code audits of a plugin, newest first. The page token is the
// place of the first audit of the page. A plugin no source lists has no audits.
func (h *Handler) ListCatalogAudits(
	ctx context.Context, r *connect.Request[v1.ListCatalogAuditsRequest],
) (*connect.Response[v1.ListCatalogAuditsResponse], error) {
	start, err := readAuditPageToken(r.Msg.GetPageToken())
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	entry, err := h.plugins.Get(ctx, r.Msg.GetId())
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, connect.NewError(connect.CodeCanceled, ctxErr)
	}
	if errors.Is(err, catalog.ErrNotFound) {
		return connect.NewResponse(&v1.ListCatalogAuditsResponse{}), nil
	}
	if err != nil && len(catalog.FindSourceErrors(err)) == 0 {
		return nil, rpcerror.NewInternalError(err)
	}
	audits := entry.Audits
	if start > len(audits) {
		return nil, connect.NewError(connect.CodeInvalidArgument, errAuditPageToken)
	}
	end := min(start+getAuditPageSize(r.Msg.GetPageSize()), len(audits))
	next := ""
	if end < len(audits) {
		next = strconv.Itoa(end)
	}
	return connect.NewResponse(&v1.ListCatalogAuditsResponse{Audits: newWireAudits(audits[start:end]), NextPageToken: next}), nil
}

func readAuditPageToken(token string) (int, error) {
	if token == "" {
		return 0, nil
	}
	start, err := strconv.Atoi(token)
	if err != nil || start < 1 {
		return 0, errAuditPageToken
	}
	return start, nil
}

func getAuditPageSize(size int32) int {
	if size <= 0 {
		return auditPageSize
	}
	return int(min(size, maxAuditPageSize))
}

// ListCatalog lists the entries after the merge. A source that failed is listed in source_errors and
// does not hide the entries of the others.
func (h *Handler) ListCatalog(
	ctx context.Context, _ *connect.Request[v1.ListCatalogRequest],
) (*connect.Response[v1.ListCatalogResponse], error) {
	listing, err := h.plugins.List(ctx)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, connect.NewError(connect.CodeCanceled, ctxErr)
	}
	if err != nil && len(listing.Errors) == 0 {
		return nil, rpcerror.NewInternalError(err)
	}
	for _, failure := range listing.Errors {
		h.handleError(failure)
	}
	entries := make([]*v1.CatalogEntry, 0, len(listing.Entries))
	for _, one := range listing.Entries {
		entries = append(entries, newWireEntry(one))
	}
	return connect.NewResponse(&v1.ListCatalogResponse{
		Entries: entries, SourceErrors: newWireSourceErrors(listing.Errors), Revocations: newWireRevocations(listing.Revocations),
	}), nil
}

// GetCatalogEntry returns the entry of one plugin, or NOT_FOUND when no source lists it.
func (h *Handler) GetCatalogEntry(
	ctx context.Context, r *connect.Request[v1.GetCatalogEntryRequest],
) (*connect.Response[v1.GetCatalogEntryResponse], error) {
	entry, err := h.plugins.Get(ctx, r.Msg.GetId())
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, connect.NewError(connect.CodeCanceled, ctxErr)
	}
	sourceErrors := newWireSourceErrors(catalog.FindSourceErrors(err))
	if errors.Is(err, catalog.ErrNotFound) {
		return connect.NewResponse(&v1.GetCatalogEntryResponse{Error: newWireErrorCode(err), SourceErrors: sourceErrors}), nil
	}
	if err != nil && len(sourceErrors) == 0 {
		return nil, rpcerror.NewInternalError(err)
	}
	return connect.NewResponse(&v1.GetCatalogEntryResponse{Entry: newWireEntry(entry), SourceErrors: sourceErrors}), nil
}

// FindCatalogEntryByTabKind returns the entry of the plugin that provides the kind of tab, or
// NOT_FOUND when none does.
func (h *Handler) FindCatalogEntryByTabKind(
	ctx context.Context, r *connect.Request[v1.FindCatalogEntryByTabKindRequest],
) (*connect.Response[v1.FindCatalogEntryByTabKindResponse], error) {
	entry, err := h.plugins.FindByTabKind(ctx, r.Msg.GetKind())
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, connect.NewError(connect.CodeCanceled, ctxErr)
	}
	sourceErrors := newWireSourceErrors(catalog.FindSourceErrors(err))
	if errors.Is(err, catalog.ErrNotFound) {
		return connect.NewResponse(&v1.FindCatalogEntryByTabKindResponse{Error: newWireErrorCode(err), SourceErrors: sourceErrors}), nil
	}
	if err != nil && len(sourceErrors) == 0 {
		return nil, rpcerror.NewInternalError(err)
	}
	return connect.NewResponse(&v1.FindCatalogEntryByTabKindResponse{Entry: newWireEntry(entry), SourceErrors: sourceErrors}), nil
}

func newWireSourceErrors(failures []*catalog.SourceError) []*v1.CatalogSourceError {
	if len(failures) == 0 {
		return nil
	}
	out := make([]*v1.CatalogSourceError, 0, len(failures))
	for _, failure := range failures {
		out = append(out, &v1.CatalogSourceError{Source: failure.Source, Message: failure.Err.Error()})
	}
	return out
}

func newWireEntry(entry catalog.Entry) *v1.CatalogEntry {
	wire := &v1.CatalogEntry{
		Id:          entry.ID,
		Name:        entry.Name,
		Version:     entry.Version,
		Description: entry.Description,
		Category:    entry.Category,
		Contributes: newWireContributes(entry.Contributes),
		Source:      entry.Source,
		State:       newWireState(entry.State),
		AuditStatus: string(entry.AuditStatus),
		Provenance:  newWireProvenance(entry.Provenance),
	}
	if entry.Incompatibility != nil {
		wire.Incompatibility = newWireIncompatibility(entry.Incompatibility.Reason)
		wire.IncompatibilityDetail = entry.Incompatibility.Detail
	}
	return wire
}

func newWireContributes(contributes manifest.Contributes) *v1.ManifestContributes {
	kinds := make([]*v1.ManifestTabKind, 0, len(contributes.TabKinds))
	for _, kind := range contributes.TabKinds {
		kinds = append(kinds, &v1.ManifestTabKind{Kind: kind.Kind, Title: kind.Title, Icon: kind.Icon})
	}
	return &v1.ManifestContributes{TabKinds: kinds, Feature: contributes.Feature, Category: contributes.Category}
}

func newWireState(state catalog.State) v1.CatalogState {
	switch state {
	case catalog.StateInstalled:
		return v1.CatalogState_CATALOG_STATE_INSTALLED
	case catalog.StateDisabled:
		return v1.CatalogState_CATALOG_STATE_DISABLED
	case catalog.StateAvailable:
		return v1.CatalogState_CATALOG_STATE_AVAILABLE
	}
	return v1.CatalogState_CATALOG_STATE_UNSPECIFIED
}

func newWireIncompatibility(reason manifest.IncompatibleReason) v1.CatalogIncompatibility {
	switch reason {
	case manifest.ReasonTarget:
		return v1.CatalogIncompatibility_CATALOG_INCOMPATIBILITY_TARGET
	case manifest.ReasonProtocol:
		return v1.CatalogIncompatibility_CATALOG_INCOMPATIBILITY_PROTOCOL
	}
	return v1.CatalogIncompatibility_CATALOG_INCOMPATIBILITY_UNSPECIFIED
}

func newWireErrorCode(err error) v1.ErrorCode {
	if errors.Is(err, catalog.ErrNotFound) {
		return v1.ErrorCode_ERROR_CODE_NOT_FOUND
	}
	return v1.ErrorCode_ERROR_CODE_UNSPECIFIED
}

func (h *Handler) getPluginDir(id string) (string, bool) {
	for _, one := range h.installed() {
		if one.Manifest.ID == id {
			return one.Dir, true
		}
	}
	return "", false
}

func newWireProvenance(provenance *catalog.Provenance) *v1.CatalogProvenance {
	if provenance == nil {
		return nil
	}
	return &v1.CatalogProvenance{Commit: provenance.Commit, CommitUrl: provenance.CommitURL, RunUrl: provenance.RunURL}
}

func newWireAudits(audits []catalog.Audit) []*v1.CatalogAudit {
	out := make([]*v1.CatalogAudit, 0, len(audits))
	for _, one := range audits {
		wire := &v1.CatalogAudit{
			Version: one.Version, Commit: one.Commit, AuditedAt: "", Status: string(one.Status), Reviewer: one.Reviewer,
			Summary: one.Summary, CharsRead: int64(one.CharsRead), CharsTotal: int64(one.CharsTotal),
			Findings: make([]*v1.CatalogAuditFinding, 0, len(one.Findings)),
		}
		if !one.AuditedAt.IsZero() {
			wire.AuditedAt = one.AuditedAt.UTC().Format(time.RFC3339)
		}
		for _, finding := range one.Findings {
			wire.Findings = append(wire.Findings, &v1.CatalogAuditFinding{
				Severity: string(finding.Severity), Rule: finding.Rule, File: finding.File, Line: checkedint.ClampInt32(finding.Line),
				Message: finding.Message, Explanation: finding.Explanation,
			})
		}
		out = append(out, wire)
	}
	return out
}

func newWireRevocations(revocations []catalog.Revocation) []*v1.CatalogRevocation {
	out := make([]*v1.CatalogRevocation, 0, len(revocations))
	for _, one := range revocations {
		out = append(out, &v1.CatalogRevocation{Id: one.PluginID, Version: one.Version, Reason: one.Reason})
	}
	return out
}
