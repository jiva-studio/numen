package search

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/sync/errgroup"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	textdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/text"
	"github.com/jiva-studio/numen/libs/core/kernel/port/textport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

func (u Search) readForQuery(ctx context.Context, v domain.Vault, query string, found []domain.SearchResult) ([]domain.SearchResult, error) {
	if len(found) == 0 {
		return nil, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	reader, err := u.readers.Open(v)
	if err != nil {
		return nil, err
	}
	of := sourceTexts{files: reader}
	// One deadline bounds every read of an owner in this search.
	reads, cancel := context.WithTimeout(ctx, sourceTimeout)
	defer cancel()
	of.readPlugin = u.getPluginReader(reads, v)
	if of.texts, err = u.texts.Open(v); err != nil {
		return nil, err
	}

	groups, order := groupByPath(found)

	fill := resultFill{
		query: query, found: found,
		filled: make([]domain.SearchResult, len(found)), keep: make([]bool, len(found)),
	}
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(u.getExtractorLimit())
	for _, source := range order {
		if gctx.Err() != nil {
			break
		}
		indices := groups[source]
		g.Go(func() error {
			return fillSource(gctx, of, source, indices, fill)
		})
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	out := make([]domain.SearchResult, 0, len(found))
	for i, k := range fill.keep {
		if k {
			out = append(out, fill.filled[i])
		}
	}
	return out, nil
}

func (u Search) getPluginReader(reads context.Context, v domain.Vault) func(string, string) (source.PluginText, error) {
	if u.pluginReader == nil {
		return nil
	}
	plugins := u.pluginReader()
	if plugins == nil {
		return nil
	}
	return func(path, hash string) (source.PluginText, error) {
		return plugins.ReadPluginSource(reads, v, path, hash)
	}
}

func (u Search) getExtractorLimit() int {
	if u.Extractors > 0 {
		return u.Extractors
	}
	return defaultExtractors
}

// resultFill is what a search fills in: the search results found, the filled copies, the
// flags of those to keep, and the query that located them.
type resultFill struct {
	query         string
	found, filled []domain.SearchResult
	keep          []bool
}

func fillSource(
	ctx context.Context, of sourceTexts, source string, indices []int, fill resultFill,
) error {
	found, filled, keep, query := fill.found, fill.filled, fill.keep, fill.query
	if err := ctx.Err(); err != nil {
		return err
	}
	first := found[indices[0]]
	content, err := of.getSourceText(ctx, first)
	if edit.IsNoNote(err) || errors.Is(err, errUnreadable) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", source, err)
	}
	prose, metadata := content.text, content.metadata
	opens := countProseOpens(prose)
	for _, i := range indices {
		if err := ctx.Err(); err != nil {
			return err
		}
		p := found[i]
		p.Text = cutSpan(prose, p.Start, p.Length)
		if p.Kind == domain.KindPlugin {
			if p.FileHash != first.FileHash || p.Text == "" {
				continue
			}
			p.Title = metadata.Title
			p.Author = metadata.Author
			p.WrittenAt = metadata.WrittenAt
		}
		p.MatchLine = findLine(prose, opens, p.Start+p.MatchOffset)
		if content.version != nil {
			p.Selector = content.version.GetSelector(p.Start + getMatchOffset(p, query))
		}
		filled[i] = p
		keep[i] = true
	}
	return nil
}

func getMatchOffset(p domain.SearchResult, query string) int {
	if p.MatchOffset != 0 {
		return p.MatchOffset
	}
	return findMatchOffset(p.Text, query)
}

func findMatchOffset(text, query string) int {
	lower := strings.ToLower(text)
	best := len(text) + 1
	for word := range strings.FieldsSeq(strings.ToLower(query)) {
		if pos := strings.Index(lower, word); pos >= 0 && pos < best {
			best = pos
		}
	}
	if best > len(text) {
		return 0
	}
	return best
}

func groupByPath(found []domain.SearchResult) (map[string][]int, []string) {
	groups := make(map[string][]int, len(found))
	order := make([]string, 0, len(found))
	for i, p := range found {
		if _, target := groups[p.Path]; !target {
			order = append(order, p.Path)
		}
		groups[p.Path] = append(groups[p.Path], i)
	}
	return groups, order
}

// sourceTexts is where a search result's text is read from: a note's own file, and
// the text version every other source was cut from.
type sourceTexts struct {
	readPlugin func(string, string) (source.PluginText, error)
	files      vaultport.VaultReader
	texts      textport.Texts
}

type sourceContent struct {
	text     string
	version  *domain.VersionText
	metadata source.PluginText
}

func (s sourceTexts) getSourceText(ctx context.Context, hit domain.SearchResult) (sourceContent, error) {
	if hit.Kind != domain.KindPlugin {
		text, version, err := s.getText(ctx, hit.Path, hit.VersionID)
		return sourceContent{text: text, version: version}, err
	}
	if s.readPlugin == nil {
		return sourceContent{}, errUnreadable
	}
	text, err := s.readPlugin(hit.Path, hit.FileHash)
	if err != nil && ctx.Err() == nil {
		return sourceContent{}, errUnreadable
	}
	return sourceContent{text: text.Text, metadata: text}, err
}

func (s sourceTexts) getText(ctx context.Context, path, version string) (string, *domain.VersionText, error) {
	if version == "" {
		raw, err := s.files.Read(ctx, path)
		if err != nil {
			return "", nil, err
		}
		return string(raw), nil, nil
	}
	if s.texts == nil {
		return "", nil, errUnreadable
	}
	doc, err := s.texts.GetVersionText(ctx, path, domain.TextVersionID(version))
	if errors.Is(err, textdomain.ErrNoText) {
		return "", nil, errUnreadable
	}
	if err != nil {
		return "", nil, err
	}
	return doc.Text, &doc, nil
}

func cutSpan(raw string, start, length int) string {
	if start < 0 || start >= len(raw) || length <= 0 {
		return ""
	}
	end := min(start+length, len(raw))
	return strings.Clone(raw[start:end])
}

func findLine(raw string, opens, start int) int {
	if start > len(raw) {
		start = len(raw)
	}
	if start <= opens {
		return 0
	}
	return strings.Count(raw[opens:start], "\n")
}

func countProseOpens(raw string) int {
	rest := strings.TrimPrefix(raw, "\ufeff")
	first, after, found := strings.Cut(rest, "\n")
	if !found || strings.TrimRight(first, "\r") != "---" {
		return 0
	}
	for pos := 0; pos < len(after); {
		lineEnd := strings.IndexByte(after[pos:], '\n')
		var line string
		var next int
		if lineEnd >= 0 {
			line = after[pos : pos+lineEnd]
			next = pos + lineEnd + 1
		} else {
			line = after[pos:]
			next = len(after)
		}
		if strings.TrimRight(line, "\r") == "---" {
			return (len(raw) - len(after)) + next
		}
		pos = next
	}
	return 0
}

// noTextReaders is a vault where no file has text.
type noTextReaders struct{}

func (noTextReaders) Open(domain.Vault) (textport.VaultTexts, error) { return nil, nil }
