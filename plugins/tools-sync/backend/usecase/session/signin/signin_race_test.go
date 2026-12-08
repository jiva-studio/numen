package signin_test

import (
	"context"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/session/signin"
)

// choiceMadeDuringRead is a choice the person makes right after the sign-in that runs read it: the first read finds none.
type choiceMadeDuringRead struct{ reads int }

func (c *choiceMadeDuringRead) Execute(context.Context) (bool, error) {
	c.reads++
	return c.reads > 1, nil
}

func TestSignIn_SignsInAgainWhenTheChoiceCameDuringTheSignIn(t *testing.T) {
	t.Parallel()
	asked := &server{}
	use := signin.NewSignIn(signin.Deps{Identity: identity{}, Server: asked, Clock: wallClock{}, Chains: nil, Choice: &choiceMadeDuringRead{}})

	current, err := use.Execute(t.Context())

	if err != nil || current.Token != "token" {
		t.Fatalf("Execute = (%+v, %v), want the session of a sign-in after the choice", current, err)
	}
	if asked.signIns != 1 {
		t.Errorf("the server was asked for %d sign-ins, want one", asked.signIns)
	}
}

func TestSignIn_RefreshSignsInAgainWhenTheChoiceCameDuringTheSignIn(t *testing.T) {
	t.Parallel()
	asked := &server{}
	use := signin.NewSignIn(signin.Deps{Identity: identity{}, Server: asked, Clock: wallClock{}, Chains: nil, Choice: &choiceMadeDuringRead{}})

	if err := use.Refresh(t.Context(), ""); err != nil {
		t.Fatalf("Refresh = %v, want a sign-in after the choice", err)
	}
	if use.GetToken() != "token" {
		t.Errorf("token = %q, want the token of the sign-in after the choice", use.GetToken())
	}
}
