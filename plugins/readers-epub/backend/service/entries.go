package service

import (
	"net/http"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/readers-epub/backend/api"
	"github.com/jiva-studio/numen/plugins/readers-epub/backend/usecase/books"
	"github.com/jiva-studio/numen/plugins/readers-epub/backend/wire/bookwire"
)

// entriesPattern is where the entries of a book's archive are served below the plugin route. The
// window requests /plugin/md.numen.readers.epub/entries/<entry>?path=<vault path>&size=<bytes>&mtime=<ns>.
const entriesPattern = "entries/{entry...}"

// EntryServer serves the entries of the books of a vault, such as the pictures a book carries.
type EntryServer struct {
	methods *bookwire.Methods
	report  func(what string, err error)
}

// NewEntryServer serves the entries the book methods read. A failure to write a response goes to report.
func NewEntryServer(methods *bookwire.Methods, report func(what string, err error)) *EntryServer {
	return &EntryServer{methods: methods, report: report}
}

// ServeHTTP answers a request for one entry: the entry is the path value "entry", the book is the
// query parameter "path", and the bytes the book was read from are the query parameters "size" and
// "mtime".
func (s *EntryServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	req := api.ReadBookEntryRequest{
		Path:     query.Get("path"),
		Entry:    r.PathValue("entry"),
		Baseline: bookwire.ParseBaseline(query.Get("size"), query.Get("mtime")),
	}
	file, err := s.methods.ReadBookEntryFile(books.WithVault(r.Context(), host.GetRequestVault(r.Header)), req)
	if err != nil {
		failure := buildAPIError(err)
		http.Error(w, failure.Error(), getStatus(failure.Code))
		return
	}
	mediaType := file.MediaType
	if mediaType == "" {
		mediaType = "application/octet-stream"
	}
	w.Header().Set("Content-Type", mediaType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// An entry is the book's own markup; served in the window's origin, a script in it would run with
	// the window's rights.
	w.Header().Set("Content-Security-Policy", "sandbox")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	// gomutants:disable-next-line CONDITIONALS_NEGATION reason="HTTP response write errors are logged to stderr"
	if _, err := w.Write(file.Body); err != nil {
		s.report("write the entry "+r.PathValue("entry"), err)
	}
}
