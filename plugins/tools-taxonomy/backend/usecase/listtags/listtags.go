// Package listtags lists the tags of a vault with the number of notes that have each and the tags set most recently.
package listtags

import (
	"context"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

	"github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/domain/tags"
)

// Reader returns the tags of every note of a vault that has tags, by path.
type Reader interface {
	GetMap(ctx context.Context, id domain.VaultID) (map[string][]string, error)
}

// Recents returns the tags set most recently in a vault, the latest first.
type Recents interface {
	ListRecent(ctx context.Context, id domain.VaultID) ([]string, error)
}

// Listing is the tags of a vault and, of the recent ones, those a note still has.
type Listing struct {
	Tags   []tags.Count
	Recent []string
}

// UseCase lists the tags of a vault.
type UseCase struct {
	reader  Reader
	recents Recents
}

// New returns the use case over the tags reader gives and the recent tags recents gives.
func New(reader Reader, recents Recents) *UseCase {
	return &UseCase{reader: reader, recents: recents}
}

// Execute returns each tag of the vault with its count, and the recent tags that some note still has, spelled
// as the notes spell them.
func (u *UseCase) Execute(ctx context.Context, id domain.VaultID) (Listing, error) {
	found, err := u.reader.GetMap(ctx, id)
	if err != nil {
		return Listing{}, fmt.Errorf("get the tags: %w", err)
	}
	recent, err := u.recents.ListRecent(ctx, id)
	if err != nil {
		return Listing{}, fmt.Errorf("get the recent tags: %w", err)
	}
	counts := tags.GetCounts(found)
	spelled := make(map[string]string, len(counts))
	for _, one := range counts {
		spelled[tags.GetKey(one.Tag)] = one.Tag
	}
	kept := []string{}
	for _, tag := range recent {
		if spelling, ok := spelled[tags.GetKey(tag)]; ok {
			kept = append(kept, spelling)
		}
	}
	return Listing{Tags: counts, Recent: kept}, nil
}
