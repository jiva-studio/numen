// Package textwire converts the texts of files between the schema and the domain.
package textwire

import (
	"github.com/jiva-studio/numen/libs/core/kernel/domain/work"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// ReadTaskSubject returns the zero value for an absent message.
func ReadTaskSubject(subject *v1.TextTaskSubject) work.TextSubject {
	return work.TextSubject{
		VaultID: domain.VaultID(subject.GetVaultId()), Path: subject.GetPath(), Kind: domain.TextKind(subject.GetKind()),
	}
}

// WriteTaskSubject omits the subject of a task without a text.
func WriteTaskSubject(subject work.TextSubject) *v1.TextTaskSubject {
	if subject == (work.TextSubject{}) {
		return nil
	}
	return &v1.TextTaskSubject{VaultId: string(subject.VaultID), Path: subject.Path, Kind: string(subject.Kind)}
}

// ReadSegments returns the segments a request holds.
func ReadSegments(segments []*v1.TextSegment) []domain.TextSegment {
	out := make([]domain.TextSegment, 0, len(segments))
	for _, s := range segments {
		segment := domain.TextSegment{Text: s.GetText(), Heading: s.GetHeading(), Selector: domain.Selector(s.GetSelector())}
		if c := s.GetLineConfidence(); c != nil {
			segment.LineConfidence = &domain.LineConfidence{Length: checkedint.ClampUint64ToInt(uint64(c.GetLength())), Score: c.GetScore()}
		}
		out = append(out, segment)
	}
	return out
}

// WriteSegments returns the message of each segment.
func WriteSegments(segments []domain.TextSegment) []*v1.TextSegment {
	out := make([]*v1.TextSegment, 0, len(segments))
	for _, s := range segments {
		segment := &v1.TextSegment{Text: s.Text, Heading: s.Heading, Selector: string(s.Selector)}
		if c := s.LineConfidence; c != nil {
			segment.LineConfidence = &v1.TextLineConfidence{Length: checkedint.ClampUint32(c.Length), Score: c.Score}
		}
		out = append(out, segment)
	}
	return out
}

// WriteVersion returns the message of a version without its text.
func WriteVersion(v domain.TextVersion) *v1.TextVersion {
	return &v1.TextVersion{
		Id: string(v.GetID()), Path: v.Path, PluginId: v.PluginID, Key: v.Key, SourceVersionId: string(v.Source),
		Kind: string(v.Kind), InputHash: v.InputHash, TextHash: v.TextHash, CreateTimeUnixMs: v.CreateTime.UnixMilli(), IsPartial: v.IsPartial,
		SourceProperty: writeSourceProperty(v.SourceProperty),
	}
}

func writeSourceProperty(p domain.TextSourceProperty) *v1.TextSourceProperty {
	if p.Key == "" {
		return nil
	}
	return &v1.TextSourceProperty{Key: p.Key, Value: p.Value}
}
