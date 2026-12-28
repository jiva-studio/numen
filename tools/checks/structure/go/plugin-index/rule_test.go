package pluginindex

import (
	"fmt"
	"reflect"
	"slices"

	"github.com/jiva-studio/numen/libs/plugin/catalog/catalog"
)

func findEntryIndex(entries []catalog.Entry, id string) int {
	return slices.IndexFunc(entries, func(one catalog.Entry) bool { return one.ID == id })
}

func getEntryDifferences(index, manifests []catalog.Entry) []string {
	var differences []string
	for _, want := range manifests {
		at := findEntryIndex(index, want.ID)
		if at < 0 {
			differences = append(differences, "the index lacks "+want.ID)
			continue
		}
		if !reflect.DeepEqual(index[at], want) {
			differences = append(differences, fmt.Sprintf("the entry of %s in the index differs from its manifest", want.ID))
		}
	}
	for _, one := range index {
		if findEntryIndex(manifests, one.ID) < 0 {
			differences = append(differences, fmt.Sprintf("the index holds %s, which has no manifest", one.ID))
		}
	}
	return differences
}
