package tags

import "slices"

// Apply returns the tags of a note after the toggles: a toggled tag the note has is removed, and one it has not is
// appended, in the order of the toggles. Tags are compared as GetKey compares them, the tags the note keeps stay in its
// order and in their spelling, and each toggle is cleaned as Clean does.
func Apply(current []string, toggles []string) []string {
	out := slices.Clone(current)
	for _, toggle := range toggles {
		clean := Clean(toggle)
		if clean == "" {
			continue
		}
		key := GetKey(clean)
		if at := slices.IndexFunc(out, func(tag string) bool { return GetKey(tag) == key }); at >= 0 {
			out = slices.Delete(out, at, at+1)
		} else {
			out = append(out, clean)
		}
	}
	return out
}

// Add returns the tags of a note with each tag of added it does not have appended, in the order of added. Tags are
// compared as GetKey compares them, the tags the note has stay in its order and in their spelling, and each added tag
// is cleaned as Clean does.
func Add(current []string, added []string) []string {
	out := slices.Clone(current)
	for _, tag := range added {
		clean := Clean(tag)
		key := GetKey(clean)
		if clean != "" && !slices.ContainsFunc(out, func(have string) bool { return GetKey(have) == key }) {
			out = append(out, clean)
		}
	}
	return out
}

// Remove returns the tags of a note without the tags of removed, and the tags of removed the note does not have, as
// given. Tags are compared as GetKey compares them, so a tag nested under a removed tag stays.
func Remove(current []string, removed []string) (kept []string, missing []string) {
	kept = slices.Clone(current)
	for _, tag := range removed {
		key := GetKey(tag)
		at := slices.IndexFunc(kept, func(have string) bool { return GetKey(have) == key })
		if at < 0 {
			missing = append(missing, tag)
			continue
		}
		kept = slices.Delete(kept, at, at+1)
	}
	return kept, missing
}
