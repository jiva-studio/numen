package pageserve

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

type pictureFixture struct {
	dir     string
	outside string
}

func newPictureFixture(t *testing.T) pictureFixture {
	t.Helper()
	dir := t.TempDir()
	outside := t.TempDir()
	files := map[string]string{
		"screenshots/light.webp": "webp bytes",
		"screenshots/shot.PNG":   "png bytes",
		"screenshots/note.jpg":   "jpg bytes",
		"screenshots/note.jpeg":  "jpeg bytes",
		"screenshots/anim.gif":   "gif bytes",
		"screenshots/logo.svg":   `<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`,
		"README.md":              "# Plugin",
		"manifest.json":          "{}",
	}
	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(outside, "secret.png"), []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "secret.png"), filepath.Join(dir, "screenshots", "link.png")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "linked")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("light.webp", filepath.Join(dir, "screenshots", "alias.webp")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "screenshots", "folder.png"), 0o755); err != nil {
		t.Fatal(err)
	}
	return pictureFixture{dir: dir, outside: outside}
}

func (f pictureFixture) getDir(id string) (string, bool) {
	if id == "notes" {
		return f.dir, true
	}
	return "", false
}

func askPicture(t *testing.T, method, path string, getDir func(string) (string, bool)) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	ServePluginPicture(rec, httptest.NewRequestWithContext(t.Context(), method, path, http.NoBody), getDir)
	return rec
}

func TestServePluginPictureAnswersAnImageOfAnInstalledPlugin(t *testing.T) {
	f := newPictureFixture(t)
	cases := map[string]struct{ contentType, body string }{
		"screenshots/light.webp": {"image/webp", "webp bytes"},
		"screenshots/shot.PNG":   {"image/png", "png bytes"},
		"screenshots/note.jpg":   {"image/jpeg", "jpg bytes"},
		"screenshots/note.jpeg":  {"image/jpeg", "jpeg bytes"},
		"screenshots/anim.gif":   {"image/gif", "gif bytes"},
		"screenshots/alias.webp": {"image/webp", "webp bytes"},
	}
	for name, want := range cases {
		rec := askPicture(t, http.MethodGet, PluginPictureRoute+"notes/"+name, f.getDir)
		if rec.Code != http.StatusOK || rec.Body.String() != want.body {
			t.Fatalf("%s = %d %q, want 200 %q", name, rec.Code, rec.Body.String(), want.body)
		}
		if got := rec.Header().Get("Content-Type"); got != want.contentType {
			t.Fatalf("%s Content-Type = %q, want %q", name, got, want.contentType)
		}
		if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
			t.Fatalf("%s X-Content-Type-Options = %q, want nosniff", name, got)
		}
	}
}

func TestServePluginPictureAnswersHeadWithoutABody(t *testing.T) {
	f := newPictureFixture(t)

	rec := askPicture(t, http.MethodHead, PluginPictureRoute+"notes/screenshots/light.webp", f.getDir)

	if rec.Code != http.StatusOK || rec.Body.Len() != 0 || rec.Header().Get("Content-Type") != "image/webp" {
		t.Fatalf("HEAD = %d %q %q, want 200, no body, image/webp", rec.Code, rec.Body.String(), rec.Header().Get("Content-Type"))
	}
}

func TestServePluginPictureLocksAnSVGDown(t *testing.T) {
	f := newPictureFixture(t)

	rec := askPicture(t, http.MethodGet, PluginPictureRoute+"notes/screenshots/logo.svg", f.getDir)

	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/svg+xml" {
		t.Fatalf("svg = %d %q, want 200 image/svg+xml", rec.Code, rec.Header().Get("Content-Type"))
	}
	want := "default-src 'none'; style-src 'unsafe-inline'; sandbox"
	if got := rec.Header().Get("Content-Security-Policy"); got != want {
		t.Fatalf("svg Content-Security-Policy = %q, want %q", got, want)
	}
}

func TestServePluginPictureAnswersNothingElse(t *testing.T) {
	f := newPictureFixture(t)
	cases := map[string]struct {
		method string
		path   string
		want   int
	}{
		"a file that is no image":           {http.MethodGet, "notes/README.md", http.StatusNotFound},
		"the manifest":                      {http.MethodGet, "notes/manifest.json", http.StatusNotFound},
		"an image that is not there":        {http.MethodGet, "notes/screenshots/none.webp", http.StatusNotFound},
		"a folder named like an image":      {http.MethodGet, "notes/screenshots/folder.png", http.StatusNotFound},
		"a plugin that is not installed":    {http.MethodGet, "ghost/screenshots/light.webp", http.StatusNotFound},
		"a link to a file outside":          {http.MethodGet, "notes/screenshots/link.png", http.StatusNotFound},
		"a link to a folder outside":        {http.MethodGet, "notes/linked/secret.png", http.StatusNotFound},
		"a path that leaves the folder":     {http.MethodGet, "notes/../notes/screenshots/light.webp", http.StatusBadRequest},
		"a path that climbs above":          {http.MethodGet, "notes/screenshots/../../secret.png", http.StatusBadRequest},
		"an absolute path":                  {http.MethodGet, "notes//etc/passwd.png", http.StatusBadRequest},
		"no file":                           {http.MethodGet, "notes/", http.StatusBadRequest},
		"no plugin":                         {http.MethodGet, "/screenshots/light.webp", http.StatusBadRequest},
		"nothing after the route":           {http.MethodGet, "", http.StatusBadRequest},
		"a method that writes":              {http.MethodPost, "notes/screenshots/light.webp", http.StatusMethodNotAllowed},
		"a method that deletes":             {http.MethodDelete, "notes/screenshots/light.webp", http.StatusMethodNotAllowed},
		"a path with a percent-encoded dot": {http.MethodGet, "notes/%2e%2e/secret.png", http.StatusBadRequest},
	}
	for name, one := range cases {
		t.Run(name, func(t *testing.T) {
			rec := askPicture(t, one.method, PluginPictureRoute+one.path, f.getDir)
			if rec.Code != one.want {
				t.Fatalf("%s %s = %d, want %d", one.method, one.path, rec.Code, one.want)
			}
			if rec.Header().Get("Content-Type") == "image/png" || rec.Body.String() == "secret" {
				t.Fatalf("%s %s served %q", one.method, one.path, rec.Body.String())
			}
		})
	}
}

func TestServePluginPictureAnswersNotFoundInAWindowWithNoPlugins(t *testing.T) {
	rec := askPicture(t, http.MethodGet, PluginPictureRoute+"notes/screenshots/light.webp", nil)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("with no plugins = %d, want 404", rec.Code)
	}
}
