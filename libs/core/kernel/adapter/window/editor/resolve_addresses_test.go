package editor_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

func onDisk(t *testing.T, root, path string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

const identified = "01M02ACGM0FYMSXNDP29C90JNR"

func getResolvedAddresses(t *testing.T, answer *v1.ResolveAddressesResponse) map[string]*v1.ResolvedAddress {
	t.Helper()
	delta := map[string]*v1.ResolvedAddress{}
	for _, one := range answer.GetResolvedAddresses() {
		delta[one.GetAddress()] = one
	}
	return delta
}

func TestResolveAddresses_ReturnsTargetNote(t *testing.T) {
	t.Parallel()
	client, _ := openVault(t, map[string]string{
		"physics/Entropy.md": "---\ntitle: Entropy\nid: " + identified + "\n---\n\nheat\n",
		"Note.md":            "---\ntitle: Note\n---\n\nprose\n",
	})

	answer, err := client.ResolveAddresses(t.Context(), connect.NewRequest(&v1.ResolveAddressesRequest{
		From:      "Note.md",
		Addresses: []string{"name://Entropy", "note://" + identified, "name://Nowhere"},
	}))
	if err != nil {
		t.Fatal(err)
	}

	landed := getResolvedAddresses(t, answer.Msg)
	for _, content := range []string{"name://Entropy", "note://" + identified} {
		one := landed[content]
		if one.GetPath() != "physics/Entropy.md" {
			t.Errorf("%q lands at %q", content, one.GetPath())
		}
		if one.GetVaultId() == "" || one.GetIsCrossed() {
			t.Errorf("%q lands in vault %q, crossed %v", content, one.GetVaultId(), one.GetIsCrossed())
		}
		if one.GetIsAmbiguous() {
			t.Errorf("%q is called ambiguous", content)
		}
	}
	if one, found := landed["name://Nowhere"]; found {
		t.Errorf("a name no note answers to lands at %q", one.GetPath())
	}
}

func TestResolveAddressesFindsTheWikilinksOfAText(t *testing.T) {
	t.Parallel()
	client, _ := openVault(t, map[string]string{
		"physics/Entropy.md": "---\ntitle: Entropy\n---\n\nheat\n",
	})

	answer, err := client.ResolveAddresses(t.Context(), connect.NewRequest(&v1.ResolveAddressesRequest{
		Text: "See [[Entropy]] and [[Nowhere|elsewhere]].\nAgain [[Entropy#Heat]] and [[Entropy]], not `[[]]` or `[[Code]]`.\n```\n[[Fenced]]\n```",
	}))
	if err != nil {
		t.Fatal(err)
	}

	type link struct{ raw, address, text string }
	var got []link
	for _, one := range answer.Msg.GetLinks() {
		got = append(got, link{one.GetRaw(), one.GetAddress(), one.GetText()})
	}
	want := []link{
		{"[[Entropy]]", "name://Entropy", "Entropy"},
		{"[[Nowhere|elsewhere]]", "name://Nowhere", "elsewhere"},
		{"[[Entropy#Heat]]", "name://Entropy", "Entropy#Heat"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("found %q, want %q", got, want)
	}
	landed := getResolvedAddresses(t, answer.Msg)
	if got := landed["name://Entropy"].GetPath(); got != "physics/Entropy.md" {
		t.Errorf("the link reaches %q", got)
	}
	if one, isFound := landed["name://Nowhere"]; isFound {
		t.Errorf("a name no note answers to lands at %q", one.GetPath())
	}
}

func TestANameReachesTheNoteAdjacentTheOneItIsSavedIn(t *testing.T) {
	t.Parallel()
	client, _ := openVault(t, map[string]string{
		"heat/Entropy.md":  "---\ntitle: Entropy\n---\n\nheat\n",
		"heat/Note.md":     "---\ntitle: Note\n---\n\nprose\n",
		"order/Entropy.md": "---\ntitle: Entropy\n---\n\norder\n",
		"order/Note.md":    "---\ntitle: Note\n---\n\nprose\n",
	})

	for from, want := range map[string]string{
		"heat/Note.md":  "heat/Entropy.md",
		"order/Note.md": "order/Entropy.md",
	} {
		answer, err := client.ResolveAddresses(t.Context(), connect.NewRequest(&v1.ResolveAddressesRequest{
			From: from, Addresses: []string{"name://Entropy"},
		}))
		if err != nil {
			t.Fatal(err)
		}

		if got := getResolvedAddresses(t, answer.Msg)["name://Entropy"].GetPath(); got != want {
			t.Errorf("written in %s it reaches %q, want %q", from, got, want)
		}
	}
}

func TestANameSeveralNotesAnswerToIsReported(t *testing.T) {
	t.Parallel()
	client, _ := openVault(t, map[string]string{
		"heat/Entropy.md":    "---\ntitle: Entropy\n---\n\nheat\n",
		"order/Entropy.md":   "---\ntitle: Entropy\n---\n\norder\n",
		"heat/steam/Note.md": "---\ntitle: Note\n---\n\nprose\n",
	})

	answer, err := client.ResolveAddresses(t.Context(), connect.NewRequest(&v1.ResolveAddressesRequest{
		From: "heat/steam/Note.md", Addresses: []string{"name://Entropy"},
	}))
	if err != nil {
		t.Fatal(err)
	}

	one := getResolvedAddresses(t, answer.Msg)["name://Entropy"]
	if one.GetPath() != "heat/Entropy.md" {
		t.Errorf("it reaches %q, want the nearest in the tree", one.GetPath())
	}
	if !one.GetIsAmbiguous() {
		t.Error("a name two notes answer to is not called ambiguous")
	}
}

func TestANameSavedInNoNoteReachesTheNoteItNames(t *testing.T) {
	t.Parallel()
	const lecture = "Seminar 1.2–1.3 — Lisbon, 9 July 1973"
	client, _ := openVault(t, map[string]string{
		"notes/" + lecture + ".md": "---\ntitle: " + lecture + "\n---\n\nprose\n",
	})

	answer, err := client.ResolveAddresses(t.Context(), connect.NewRequest(&v1.ResolveAddressesRequest{
		From: "", Addresses: []string{"name://" + lecture},
	}))
	if err != nil {
		t.Fatal(err)
	}

	one := getResolvedAddresses(t, answer.Msg)["name://"+lecture]
	if one.GetPath() != "notes/"+lecture+".md" {
		t.Errorf("it reaches %q", one.GetPath())
	}
	if one.GetIsAmbiguous() {
		t.Error("one note answers to that name and it was called ambiguous")
	}
}

func TestResolveAddresses_DeduplicatesAddresses(t *testing.T) {
	t.Parallel()
	client, _ := openVault(t, map[string]string{
		"Entropy.md": "---\ntitle: Entropy\n---\n\nheat\n",
	})

	answer, err := client.ResolveAddresses(t.Context(), connect.NewRequest(&v1.ResolveAddressesRequest{
		Addresses: []string{"name://Entropy", "name://Entropy"},
	}))
	if err != nil {
		t.Fatal(err)
	}

	if got := answer.Msg.GetResolvedAddresses(); len(got) != 1 {
		t.Fatalf("reached = %+v, want the one address asked about", got)
	}
}

// The window creates a note from the request: a name, and the one link that
// places it relative to the originating note.
