package hosttest

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

func (v *Vault) ListParseProblems(ctx context.Context) ([]domain.VaultProblem, error) {
	v.world.mu.Lock()
	defer v.world.mu.Unlock()
	if err := v.checkContext(ctx); err != nil {
		return nil, err
	}
	notes := v.parsed()
	var out []domain.VaultProblem
	for _, p := range listSortedPaths(notes) {
		for _, detail := range notes[p].Problems {
			out = append(out, domain.VaultProblem{Path: p, Kind: domain.CheckParse, Detail: detail})
		}
	}
	return out, nil
}
