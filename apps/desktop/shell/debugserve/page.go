//go:build numen_debug

package debugserve

import (
	"bytes"
	_ "embed"
	"maps"
	"net/http"
	"net/http/httptest"
	"runtime/pprof"
	"strconv"
	"strings"
)

// fetchRoute is where the page finds the script that sends its calls as PUT.
const fetchRoute = "/numen-debug/fetch.js"

// goroutinesRoute is where the acceptance driver reads the stacks of all goroutines after a failed scenario.
const goroutinesRoute = "/numen-debug/goroutines"

// stackDebugLevel makes the goroutine profile the text a panic prints, with the state and the wait of each goroutine.
const stackDebugLevel = 2

//go:embed fetch.js
var fetchScript []byte

func newHandler(handler http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == fetchRoute:
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			writeBody(w, fetchScript)
		case r.URL.Path == goroutinesRoute:
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			if err := pprof.Lookup("goroutine").WriteTo(w, stackDebugLevel); err != nil {
				return
			}
		case r.Method == http.MethodPut:
			r.Method = http.MethodPost
			handler.ServeHTTP(w, r)
		case r.Method == http.MethodGet && isPage(r.URL.Path):
			writePage(w, r, handler)
		default:
			handler.ServeHTTP(w, r)
		}
	})
}

func isPage(path string) bool {
	return path == "" || path == "/" || path == "/index.html"
}

func writePage(w http.ResponseWriter, r *http.Request, handler http.Handler) {
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, r)
	body := rec.Body.Bytes()
	if strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") {
		body = addScript(body)
	}
	maps.Copy(w.Header(), rec.Header())
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(rec.Code)
	writeBody(w, body)
}

func writeBody(w http.ResponseWriter, body []byte) {
	if _, err := w.Write(body); err != nil {
		return
	}
}

func addScript(page []byte) []byte {
	head := []byte("<head>")
	headEnd := bytes.Index(page, head)
	if headEnd < 0 {
		return page
	}
	headEnd += len(head)
	tag := []byte(`<script src="` + fetchRoute + `"></script>`)
	return append(page[:headEnd:headEnd], append(tag, page[headEnd:]...)...)
}
