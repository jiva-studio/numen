package identity

import (
	"crypto/subtle"
	"slices"
	"strings"
	"sync"
)

// generatedWords holds the words the core made for the identity that is being created, until they are used or replaced,
// and whether GetOrCreateIdentity created the identity of them while they were held.
type generatedWords struct {
	mu        sync.Mutex
	words     []string
	isClaimed bool
}

func (g *generatedWords) put(words []string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	clear(g.words)
	g.words = slices.Clone(words)
	g.isClaimed = false
}

func (g *generatedWords) hasSameWords(words []string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(g.words) == 0 || len(words) != len(g.words) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(strings.Join(normalizeWords(words), " ")), []byte(strings.Join(g.words, " "))) == 1
}

func (g *generatedWords) drop() {
	g.mu.Lock()
	defer g.mu.Unlock()
	clear(g.words)
	g.words = nil
	g.isClaimed = false
}

func (g *generatedWords) claim() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(g.words) > 0 {
		g.isClaimed = true
	}
	return slices.Clone(g.words)
}

func (g *generatedWords) isClaimedBy(words []string) bool {
	if !g.hasSameWords(words) {
		return false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.isClaimed
}

func normalizeWords(words []string) []string {
	out := make([]string, len(words))
	for i, word := range words {
		out[i] = strings.ToLower(strings.TrimSpace(word))
	}
	return out
}

type wordsHold interface {
	put(words []string)
	hasSameWords(words []string) bool
	drop()
	claim() []string
	isClaimedBy(words []string) bool
}
