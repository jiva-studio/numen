package shareinvite

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/relay"
)

func startLink(t *testing.T, env *unitEnv, folder string) SharedLink {
	t.Helper()
	go func() { <-env.hub.tasks }()
	started, err := NewStart(env.deps, env.hub).Execute(t.Context(), "vault-1", folder)
	if err != nil {
		t.Fatal(err)
	}
	return started
}

func TestStart_NamesTheFolderInTheLinkAndTheVaultForTheWholeVault(t *testing.T) {
	t.Parallel()
	for folder, want := range map[string]string{"": "My Vault", "Recipes/Food": "Food"} {
		env := newUnitEnv(newUnitPerson(t))

		started := startLink(t, env, folder)

		invitation, err := env.deps.Links.ParseLink(started.Link)
		if err != nil || invitation.Folder != want {
			t.Errorf("the link of the folder %q names %q, %v, want %q", folder, invitation.Folder, err, want)
		}
	}
}

func TestStart_ExpiresWithTheChannelAndAfterADayAtMost(t *testing.T) {
	t.Parallel()
	for lifetime, want := range map[time.Duration]time.Duration{time.Hour: time.Hour, 2 * MaxLifetime: MaxLifetime} {
		env := newUnitEnv(newUnitPerson(t))
		start := env.clock.Now()
		env.relay.createFn = func(context.Context) (relay.Channel, error) {
			return relay.Channel{ID: bytes.Repeat([]byte{0x42}, idSize), ExpiresAt: start.Add(lifetime)}, nil
		}

		started := startLink(t, env, "Food")

		if got := started.ExpiresAt.Sub(start); got != want {
			t.Errorf("the link to a channel of %v works for %v, want %v", lifetime, got, want)
		}
	}
}
