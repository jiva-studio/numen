package serving

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/model"
)

func TestLocalEmbeddingQueriesAndIndexBatchesWaitAtTheirOwnPriority(t *testing.T) {
	stopped := errors.New("queue stopped")
	for _, role := range []model.Role{model.RoleQuery, model.RoleDocument} {
		srv, _ := newRecordedServer(t, func(p *Ports) {
			p.Queue = func(_ context.Context, work host.Work) (host.Turn, error) {
				if work.IsUserStarted != (role == model.RoleQuery) {
					t.Errorf("role %d requested priority %v", role, work.IsUserStarted)
				}
				return nil, stopped
			}
		})
		if _, err := srv.EmbedTexts(t.Context(), role, []string{"text"}); !errors.Is(err, stopped) {
			t.Fatalf("role %d: %v", role, err)
		}
	}
}

type countedTurn struct {
	grantedTurn
	releases *int
}

func (c countedTurn) Release() error {
	*c.releases++
	return nil
}

func TestLocalEmbeddingReleasesItsTurn(t *testing.T) {
	releases := 0
	srv := newServerWith(func(p *Ports) {
		p.Queue = func(context.Context, host.Work) (host.Turn, error) { return countedTurn{releases: &releases}, nil }
	})

	if _, err := srv.EmbedTexts(t.Context(), model.RoleDocument, []string{"text"}); err != nil {
		t.Fatal(err)
	}

	if releases != 1 {
		t.Errorf("released the turn %d times, want once", releases)
	}
}
