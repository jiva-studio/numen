package source

import (
	"slices"
	"strings"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// FileKey is what recognizes a file at another path: its kind, the identifier in a
// note's frontmatter, its size and the hash of its bytes. An empty ID or Hash
// matches nothing.
type FileKey struct {
	Path string
	Kind domain.SourceKind
	ID   string
	Size int64
	Hash string
}

// Move is a file that left one path and was found at another. IsEdited is set when its bytes differ
// from the indexed ones, or when either hash is unknown.
type Move struct {
	From     string
	To       string
	IsEdited bool
}

type moveKey struct {
	kind domain.SourceKind
	id   string
	size int64
	hash string
}

// MatchMoves pairs files that left their paths with files found at new paths: first
// by the note identifier, then by size and content hash among the files left
// unpaired. A key pairs two files only when exactly one vanished and exactly one
// added file of the same kind carry it; every other file stays unpaired. The moves
// are ordered by their new path.
func MatchMoves(vanished, added []FileKey) []Move {
	oldHashes, newHashes := getHashes(vanished), getHashes(added)
	moves := matchByKey(vanished, added, getIDKey)
	vanished = slices.DeleteFunc(slices.Clone(vanished), func(f FileKey) bool {
		return slices.ContainsFunc(moves, func(m Move) bool { return m.From == f.Path })
	})
	added = slices.DeleteFunc(slices.Clone(added), func(f FileKey) bool {
		return slices.ContainsFunc(moves, func(m Move) bool { return m.To == f.Path })
	})
	moves = append(moves, matchByKey(vanished, added, getContentKey)...)
	for i, move := range moves {
		oldHash, newHash := oldHashes[move.From], newHashes[move.To]
		moves[i].IsEdited = oldHash == "" || oldHash != newHash
	}
	slices.SortFunc(moves, func(a, b Move) int { return strings.Compare(a.To, b.To) })
	return moves
}

func getHashes(files []FileKey) map[string]string {
	hashes := make(map[string]string, len(files))
	for _, f := range files {
		hashes[f.Path] = f.Hash
	}
	return hashes
}

func getIDKey(f FileKey) (moveKey, bool) {
	return moveKey{kind: f.Kind, id: f.ID}, f.ID != ""
}

func getContentKey(f FileKey) (moveKey, bool) {
	return moveKey{kind: f.Kind, size: f.Size, hash: f.Hash}, f.Hash != ""
}

func matchByKey(vanished, added []FileKey, getKey func(FileKey) (moveKey, bool)) []Move {
	from, to := getUniquePaths(vanished, getKey), getUniquePaths(added, getKey)
	var moves []Move
	for key, path := range from {
		if target, ok := to[key]; ok {
			moves = append(moves, Move{From: path, To: target})
		}
	}
	return moves
}

func getUniquePaths(files []FileKey, getKey func(FileKey) (moveKey, bool)) map[moveKey]string {
	paths := make(map[moveKey]string, len(files))
	repeated := make(map[moveKey]bool)
	for _, f := range files {
		key, ok := getKey(f)
		if !ok {
			continue
		}
		if _, isTaken := paths[key]; isTaken {
			repeated[key] = true
		}
		paths[key] = f.Path
	}
	for key := range repeated {
		delete(paths, key)
	}
	return paths
}
