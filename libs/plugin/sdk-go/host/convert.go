package host

import (
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

func readFileStat(f *v1.FileStat) domain.FileStat {
	if f == nil {
		return domain.FileStat{}
	}
	return domain.FileStat{
		Path: f.GetPath(), Kind: readKind(f), Size: f.GetSize(), ModTime: time.Unix(0, f.GetMtime()),
		Hash: f.GetHash(), Version: f.GetVersion(),
	}
}

func readKind(f *v1.FileStat) domain.SourceKind {
	switch {
	case f.GetIsNote():
		return domain.KindNote
	case f.GetPath() == "":
		return ""
	default:
		return domain.KindFile
	}
}

func writeFileStat(f domain.FileStat) *v1.FileStat {
	if f.IsZero() {
		return nil
	}
	return &v1.FileStat{
		Path: f.Path, Size: f.Size, Mtime: f.ModTime.UnixNano(), IsNote: f.Kind == domain.KindNote,
		Hash: f.Hash, Version: f.Version,
	}
}

func readLink(l *v1.HostLink) domain.ResolvedLink {
	return domain.ResolvedLink{
		Link: domain.Link{
			Target: domain.Address{Scheme: l.GetTargetScheme(), Value: l.GetTargetValue()},
			Role:   readRole(l.GetRole()),
			Type:   l.GetLinkType(),
			Note:   l.GetNote(),
			Label:  l.GetLabel(),
			Marker: readMarker(l.GetMarker()),
		},
		From:        l.GetFrom(),
		To:          l.GetTo(),
		ToVault:     domain.VaultID(l.GetToVault()),
		IsAmbiguous: l.GetIsAmbiguous(),
	}
}

func readLinks(links []*v1.HostLink) []domain.ResolvedLink {
	out := make([]domain.ResolvedLink, 0, len(links))
	for _, one := range links {
		out = append(out, readLink(one))
	}
	return out
}
