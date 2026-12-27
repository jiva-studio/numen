package hosttest

import (
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	notesdomain "github.com/jiva-studio/numen/libs/shared/note/domain"
)

func (v *Vault) getBacklinks(notes map[string]domain.Note, to string) []domain.ResolvedLink {
	target, ok := notes[to]
	if !ok {
		return nil
	}
	base := notesdomain.NormalizeName(domain.GetBasename(to))
	var out []domain.ResolvedLink
	for _, from := range listSortedPaths(notes) {
		for _, l := range notes[from].Links {
			mayReach := (l.Target.Scheme == domain.SchemeNote && target.ID != "" && l.Target.Value == target.ID) ||
				(l.Target.Scheme == domain.SchemeName && notesdomain.NormalizeName(notesdomain.LinkName(l.Target.Value)) == base)
			if !mayReach {
				continue
			}
			r := domain.ResolvedLink{Link: l, From: from}
			v.resolve(notes, from, &r)
			if r.To == to && r.ToVault == v.vault.ID {
				out = append(out, r)
			}
		}
	}
	return out
}
