package service

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
)

func TestADeletedAccountIsOpenedAgainOnlyByARequestOfThePerson(t *testing.T) {
	w := newWorld(t, "session-1")
	w.signIn.DeleteAccount()

	usage := w.readUsage(t)
	_, embedErr := llm.Embed(t.Context(), w.caller, &llm.EmbedRequest{Texts: []string{"passage: Low tide at noon"}}, connection.PriorityBackground)

	if usage.Code == "" || embedErr == nil || w.signIn.CountSignIns() != 0 {
		t.Fatalf("the usage answered %+v and the indexing %v after %d sign-ins, want both refused", usage, embedErr, w.signIn.CountSignIns())
	}
	if _, err := askTurn(t, w.caller, "Where does the heron nest?"); err != nil || w.signIn.CountReopenings() != 1 {
		t.Errorf("the chat answered %v after %d reopenings, want the account opened again", err, w.signIn.CountReopenings())
	}
}

func TestAChatWhoseAccountWasDeletedMeanwhileIsRefusedOnceBeforeItOpensTheAccountAgain(t *testing.T) {
	w := newWorld(t, "session-1", "session-2")
	if _, err := askTurn(t, w.caller, "Hello"); err != nil {
		t.Fatal(err)
	}
	w.signIn.DeleteAccount()

	refreshErr := w.built.personSessions.Refresh(t.Context(), "session-1")

	if refreshErr == nil || w.signIn.CountReopenings() != 0 {
		t.Fatalf("Refresh = %v after %d reopenings, want the refusal of the deleted account", refreshErr, w.signIn.CountReopenings())
	}
	if _, err := w.built.personSessions.GetAccess(t.Context()); err != nil || w.signIn.CountReopenings() != 1 {
		t.Errorf("GetAccess of the next request = %v after %d reopenings, want the account opened again", err, w.signIn.CountReopenings())
	}
}
