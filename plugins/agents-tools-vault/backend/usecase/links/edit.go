package links

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/linkrule"
)

// LinkChange is a link to write into the frontmatter of a note, or the change of the links a note has
// to the target at Address.
type LinkChange struct {
	From    string
	Address string
	Role    string
	Type    string
	Label   string
	Note    string
}

// Add writes the links into the frontmatter of their notes and returns, for each link in the order
// given, the error that kept it from being written, or nil. The host reads each note and writes against
// what it read, so a note that changes between that read and the write is left alone and its links get
// an error. A link that cannot be written does not stop the others.
func (u *UseCase) Add(ctx context.Context, links []LinkChange) ([]error, error) {
	if len(links) == 0 {
		return nil, errors.New("links is required")
	}
	results := make([]error, len(links))
	additions := make([]host.LinkAddition, 0, len(links))
	positions := make([]int, 0, len(links))
	for i, link := range links {
		addition, err := newAddition(link)
		if err != nil {
			results[i] = err
			continue
		}
		additions = append(additions, addition)
		positions = append(positions, i)
	}
	if len(additions) == 0 {
		return results, nil
	}
	added, err := u.editor.AddLinks(ctx, additions)
	if err != nil {
		return nil, fmt.Errorf("write the links: %w", err)
	}
	if len(added) != len(additions) {
		return nil, fmt.Errorf("the host returned %d of %d links", len(added), len(additions))
	}
	for j, one := range added {
		if one.Err != nil {
			i := positions[j]
			results[i] = describeWriteError(links[i].From, one.Err)
		}
	}
	return results, nil
}

// Update changes the role, type, label or note of the links a note has to a target and returns the path
// of the note.
func (u *UseCase) Update(ctx context.Context, in LinkChange) (string, error) {
	target, role, err := newTarget(in)
	if err != nil {
		return "", err
	}
	change := domain.Link{Role: role, Type: in.Type, Note: in.Note, Label: in.Label, Marker: domain.MarkerNone}
	if _, err := u.editor.UpdateLinks(ctx, in.From, target, change, domain.FileStat{}); err != nil {
		return "", describeWriteError(in.From, err)
	}
	return in.From, nil
}

// Remove removes the links a note has to a target, or only the link of one role, and returns the path of
// the note. Remove reads From, Address and Role of the change.
func (u *UseCase) Remove(ctx context.Context, in LinkChange) (string, error) {
	target, role, err := newTarget(in)
	if err != nil {
		return "", err
	}
	if _, err := u.editor.RemoveLinks(ctx, in.From, target, role, domain.FileStat{}); err != nil {
		return "", describeWriteError(in.From, err)
	}
	return in.From, nil
}

func newTarget(in LinkChange) (domain.Address, domain.LinkRole, error) {
	target := domain.ParseAddress(in.Address)
	if target.Value == "" {
		return domain.Address{}, "", errors.New("address is required")
	}
	role := domain.LinkRole(in.Role)
	if err := linkrule.CheckRole(role); err != nil {
		return domain.Address{}, "", err
	}
	if strings.TrimSpace(in.From) == "" {
		return domain.Address{}, "", errors.New("from is required")
	}
	return target, role, nil
}

func newAddition(in LinkChange) (host.LinkAddition, error) {
	link := domain.Link{
		Target: domain.ParseAddress(in.Address),
		Role:   domain.LinkRole(in.Role),
		Type:   in.Type,
		Note:   in.Note,
		Label:  in.Label,
		Marker: domain.MarkerNone,
	}
	if err := linkrule.CheckWritable(link); err != nil {
		return host.LinkAddition{}, err
	}
	return host.LinkAddition{From: in.From, Baseline: domain.FileStat{}, Link: link}, nil
}

func describeWriteError(notePath string, err error) error {
	if errors.Is(err, host.ErrStale) {
		return fmt.Errorf("%s changed while the links were written, and is unchanged by this call; call again: %w", notePath, err)
	}
	return err
}
