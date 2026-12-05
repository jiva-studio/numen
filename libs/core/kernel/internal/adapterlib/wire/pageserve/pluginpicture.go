package pageserve

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// PluginPictureRoute is the path prefix where the pictures of an installed plugin's folder are served,
// whether the plugin is enabled or not: /plugin-pictures/<id>/<rest> is the picture <rest> of the folder.
// Nothing here starts a plugin.
const PluginPictureRoute = "/plugin-pictures/"

// pluginPicturePolicy keeps the scripts and the requests of a picture from running, SVG included.
const pluginPicturePolicy = "default-src 'none'; style-src 'unsafe-inline'; sandbox"

// ServePluginPicture writes a picture, a regular file of an image type, of the folder of the plugin the
// request names and always answers the request. getPluginDir is the folder of an installed plugin, enabled
// or not, and nil where the window has no plugins.
func ServePluginPicture(w http.ResponseWriter, r *http.Request, getPluginDir func(id string) (string, bool)) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	id, name, ok := parsePluginPicturePath(r.URL.Path)
	if !ok {
		http.Error(w, "invalid plugin picture path", http.StatusBadRequest)
		return
	}
	contentType, isPicture := getPluginPictureType(name)
	if !isPicture || getPluginDir == nil {
		http.Error(w, "plugin picture not found", http.StatusNotFound)
		return
	}
	pluginDir, isInstalled := getPluginDir(id)
	if !isInstalled {
		http.Error(w, "plugin picture not found", http.StatusNotFound)
		return
	}
	content, info, err := readPluginPicture(r.Context(), pluginDir, name)
	if err != nil {
		answerPluginPictureError(w, err)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", pluginPicturePolicy)
	http.ServeContent(w, r, info.Name(), info.ModTime(), bytes.NewReader(content))
}

func readPluginPicture(ctx context.Context, pluginDir, name string) (_ []byte, _ os.FileInfo, err error) {
	file, info, err := openPluginAsset(ctx, pluginDir, name)
	if err != nil {
		return nil, nil, err
	}
	defer closeAndJoin(&err, file)
	if !info.Mode().IsRegular() {
		return nil, nil, os.ErrNotExist
	}
	content, err := io.ReadAll(file)
	return content, info, err
}

func parsePluginPicturePath(urlPath string) (id, name string, ok bool) {
	id, name, found := strings.Cut(strings.TrimPrefix(urlPath, PluginPictureRoute), "/")
	if !found || id == "" || name == "" || !filepath.IsLocal(name) {
		return "", "", false
	}
	return id, name, true
}

func answerPluginPictureError(w http.ResponseWriter, err error) {
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, os.ErrPermission) || errors.Is(err, errPluginAssetEscapes) {
		http.Error(w, "plugin picture not found", http.StatusNotFound)
		return
	}
	http.Error(w, "cannot read plugin picture", http.StatusInternalServerError)
}

func getPluginPictureType(name string) (string, bool) {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".webp":
		return "image/webp", true
	case ".png":
		return "image/png", true
	case ".jpg", ".jpeg":
		return "image/jpeg", true
	case ".gif":
		return "image/gif", true
	case ".svg":
		return "image/svg+xml", true
	}
	return "", false
}
