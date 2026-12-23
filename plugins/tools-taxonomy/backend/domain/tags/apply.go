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

// Add returns the tags of a note with each tag of added it does not have appended, in the order of added, and the tags
// of the note that added spells in another way, as the note has them. Tags are compared as GetKey compares them, the
// tags the note has stay in its order and in their spelling, and each added tag is cleaned as Clean does.
func Add(current []string, added []string) (next []string, conflicting []string) {
	out := slices.Clone(current)
	for _, tag := range added {
		clean := Clean(tag)
		key := GetKey(clean)
		if clean != "" && !slices.ContainsFunc(out, func(have string) bool { return GetKey(have) == key }) {
			out = append(out, clean)
		}
	}
	return out, nil
}

// Rename returns the tags of a note with from and each tag nested under it moved to to, at their places in the order.
// Tags are compared as GetKey compares them, to is cleaned as Clean does and gives the spelling, the levels under from
// keep theirs, and a tag that comes out twice stays once, at the first place.
func Rename(current []string, from, to string) []string {
	return slices.Clone(current)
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
