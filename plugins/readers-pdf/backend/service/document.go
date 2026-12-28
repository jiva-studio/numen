package service

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/api"
	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/usecase/document"
)

// DocumentServer answers the document methods of the plugin API. Each call works the vault its Numen-Vault
// header names.
type DocumentServer struct {
	reader *document.Reader
	report func(what string, err error)
}

// NewDocumentServer returns a DocumentServer that answers from reader. The cause of a failure to
// open a file goes to report.
func NewDocumentServer(reader *document.Reader, report func(what string, err error)) *DocumentServer {
	return &DocumentServer{reader: reader, report: report}
}

// Mount registers the document methods on api and returns the first failure to mount one.
func (s *DocumentServer) Mount(service *server.API) error {
	server.Handle(service, "GetDocument", s.GetDocument)
	server.Handle(service, "GetHighlights", s.GetHighlights)
	// gomutants:disable-next-line RETURN_ERROR_NIL reason="Mount returns any registration error accumulated on api"
	return service.Err()
}

// GetDocument returns the size of each page of the PDF and the stat of the file it read.
func (s *DocumentServer) GetDocument(ctx context.Context, req api.GetDocumentRequest) (api.GetDocumentResponse, error) {
	if req.Path == "" {
		return api.GetDocumentResponse{}, server.NewAPIError(server.CodeInvalidArgument, "error.pathRequired")
	}
	pages, stat, err := s.reader.GetPages(ctx, host.GetRequestVault(server.GetHeader(ctx)), req.Path)
	if err != nil {
		return api.GetDocumentResponse{}, s.buildAPIError(req.Path, err)
	}
	out := api.GetDocumentResponse{Pages: make([]api.Page, 0, len(pages)), Stat: &api.FileStat{Path: stat.Path, Size: stat.Size, Mtime: stat.ModTime.UnixNano()}}
	for _, page := range pages {
		out.Pages = append(out.Pages, api.Page{Width: page.Width, Height: page.Height})
	}
	return out, nil
}

// GetHighlights places each range of the file's live text version on the pages.
func (s *DocumentServer) GetHighlights(ctx context.Context, req api.GetHighlightsRequest) (api.GetHighlightsResponse, error) {
	if req.Path == "" {
		return api.GetHighlightsResponse{}, server.NewAPIError(server.CodeInvalidArgument, "error.pathRequired")
	}
	ranges := make([]domain.ByteRange, 0, len(req.Ranges))
	for _, one := range req.Ranges {
		ranges = append(ranges, domain.ByteRange{Start: one.Start, End: one.End})
	}
	runs, err := s.reader.GetHighlights(ctx, host.GetRequestVault(server.GetHeader(ctx)), req.Path, ranges)
	if err != nil {
		return api.GetHighlightsResponse{}, s.buildAPIError(req.Path, err)
	}
	out := api.GetHighlightsResponse{Runs: make([]api.DocumentRun, 0, len(runs))}
	for _, run := range runs {
		out.Runs = append(out.Runs, api.DocumentRun{Places: writePlaces(run)})
	}
	return out, nil
}

func (s *DocumentServer) buildAPIError(path string, err error) error {
	var badRange *document.RangeError
	switch {
	case errors.As(err, &badRange):
		return server.NewAPIError(server.CodeInvalidArgument, err.Error())
	case errors.Is(err, document.ErrOpen):
		return server.NewAPIError(server.CodeFailedPrecondition, s.describeOpenError(path, err))
	case errors.Is(err, document.ErrPageSize), errors.Is(err, document.ErrClose):
		return server.NewAPIError(server.CodeInternal, err.Error())
	case errors.Is(err, document.ErrText):
		return server.NewAPIError(server.CodeUnavailable, err.Error())
	default:
		return readVaultError(err)
	}
}

func (s *DocumentServer) describeOpenError(path string, err error) string {
	switch {
	case errors.Is(err, document.ErrEncrypted):
		return "error.encrypted"
	case errors.Is(err, document.ErrNotPDF):
		return "error.notPDF"
	}
	s.report("open "+path, err)
	return "error.openFailed"
}

func writePlaces(places []document.Place) []api.DocumentPlace {
	out := make([]api.DocumentPlace, 0, len(places))
	for _, place := range places {
		rects := make([]api.DocumentRect, 0, len(place.Rects))
		for _, rect := range place.Rects {
			rects = append(rects, api.DocumentRect{MinX: rect.MinX, MinY: rect.MinY, MaxX: rect.MaxX, MaxY: rect.MaxY})
		}
		out = append(out, api.DocumentPlace{Page: place.Page, Rects: rects})
	}
	return out
}
