// Package playerpage renders the page that frames the player of a link's video.
package playerpage

import (
	"bytes"
	"html/template"
)

// page holds one player and nothing else. The player is sent the origin of the page as the Referer,
// which the site checks before it plays.
const page = `<!doctype html>
<html><head><meta charset="utf-8"><title>{{.Address}}</title>
<style>html,body{margin:0;height:100%;background:#000}iframe{border:0;width:100%;height:100%}</style>
</head><body>
<iframe src="{{.Player}}" title="{{.Address}}" allow="fullscreen; picture-in-picture; encrypted-media"
  referrerpolicy="strict-origin-when-cross-origin"
  sandbox="allow-scripts allow-same-origin allow-popups allow-presentation"></iframe>
</body></html>
`

// Renderer renders the page as HTML.
type Renderer struct{}

// RenderPlayerPage returns the page that frames the player at the address player for the link at
// the address link.
func (Renderer) RenderPlayerPage(link, player string) ([]byte, error) {
	parsed, err := template.New("player").Parse(page)
	// gomutants:disable-next-line BRANCH_IF reason="the constant page always parses"
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if err := parsed.Execute(&out, struct {
		Address string
		Player  string
		// gomutants:disable-next-line BRANCH_IF reason="The template reads two string fields and writes to a bytes.Buffer."
	}{Address: link, Player: player}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
