package vault

import (
	"maps"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vaultdata"
)

func TestTheTextsOfAnEntryAreTheOnesOfEachLanguageOfItsOwnerThatHasTheKey(t *testing.T) {
	entry := vaultdata.Entry{Owner: "sample.search", Locales: map[string]string{
		"en": `{"data.title": "Embeddings"}`,
		"ru": `{"data.title": "Эмбеддинги"}`,
		"de": `{"other": "Anderes"}`,
	}}

	if got, want := getEntryTexts(entry, "data.title"), map[string]string{"en": "Embeddings", "ru": "Эмбеддинги"}; !maps.Equal(got, want) {
		t.Errorf("getEntryTexts() = %v, want %v", got, want)
	}
	if got, want := getEntryTexts(entry, "data.unknown"), map[string]string{"en": "data.unknown"}; !maps.Equal(got, want) {
		t.Errorf("getEntryTexts() = %v, want %v", got, want)
	}
}

func TestTheTextsOfAnEntryOfTheCoreAreThoseOfTheCore(t *testing.T) {
	got := getEntryTexts(vaultdata.Entry{}, "setting.vaults.folder")

	if got["en"] != "Folder for new vaults" || got["ru"] == "" {
		t.Errorf("getEntryTexts() = %v, want the texts of the core", got)
	}
}
