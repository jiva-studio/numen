package editor_test

import (
	"os"
	"path/filepath"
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
		"heat/Order.md":      "# Order\n",
		"art/Order.md":       "# Order\n",
		"heat/Note.md":       "---\ntitle: Note\n---\n\nprose\n",
		"heat/steam/Low.md":  "# Low\n",
		"heat/Work.md":       "# Work\n",
		"art/Work.md":        "# Work\n",
	})

	answer, err := client.ResolveAddresses(t.Context(), connect.NewRequest(&v1.ResolveAddressesRequest{
		From:      "heat/Note.md",
		Addresses: []string{"name://Entropy", "note://" + identified, "name://Order", "name://Nowhere"},
	}))
	if err != nil {
		t.Fatal(err)
	}

	landed := getResolvedAddresses(t, answer.Msg)
	for content, want := range map[string]string{
		"name://Entropy":       "physics/Entropy.md",
		"note://" + identified: "physics/Entropy.md",
		"name://Order":         "heat/Order.md",
	} {
		one := landed[content]
		if one.GetPath() != want {
			t.Errorf("%q lands at %q, want %q", content, one.GetPath(), want)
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

	// The note is in a folder below one of the two, so the name alone decides.
	below, err := client.ResolveAddresses(t.Context(), connect.NewRequest(&v1.ResolveAddressesRequest{
		From: "heat/steam/Low.md", Text: "See [[Work|the heap]].",
	}))
	if err != nil {
		t.Fatal(err)
	}
	links := below.Msg.GetLinks()
	if len(links) != 1 || links[0].GetRaw() != "[[Work|the heap]]" || links[0].GetAddress() != "name://Work" || links[0].GetText() != "the heap" {
		t.Errorf("the links of the text are %v", links)
	}
	if one := getResolvedAddresses(t, below.Msg)["name://Work"]; one.GetPath() != "heat/Work.md" || !one.GetIsAmbiguous() {
		t.Errorf("the name of two notes lands at %q, ambiguous %v", one.GetPath(), one.GetIsAmbiguous())
	}

	loose, err := client.ResolveAddresses(t.Context(), connect.NewRequest(&v1.ResolveAddressesRequest{Addresses: []string{"name://Entropy"}}))
	if err != nil {
		t.Fatal(err)
	}
	if got := getResolvedAddresses(t, loose.Msg)["name://Entropy"].GetPath(); got != "physics/Entropy.md" {
		t.Errorf("a name written in no note lands at %q", got)
	}
}

func TestResolveAddressesRejectsAVaultTheWindowDoesNotShow(t *testing.T) {
	t.Parallel()
	client, _ := openVault(t, map[string]string{"Entropy.md": "heat\n"})

	_, err := client.ResolveAddresses(t.Context(), connect.NewRequest(&v1.ResolveAddressesRequest{
		VaultId: "elsewhere", Text: "[[Entropy]]",
	}))

	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("got %v, want invalid argument", err)
	}
}
