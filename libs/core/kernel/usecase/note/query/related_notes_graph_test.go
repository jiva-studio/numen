package query_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note/query"
	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/port/noteport"
)

const graphVault domain.VaultID = "graph"

// graph is a hand-written link set for a vault: the outgoing and incoming links
// of each note, in return order.
type graph struct {
	noteport.LinkBatches
	out     map[string][]domain.ResolvedLink
	in      map[string][]domain.ResolvedLink
	failOut string
	failIn  string
	err     error
}

func (g graph) ListLinks(_ context.Context, _ domain.VaultID, from string) ([]domain.ResolvedLink, error) {
	if from == g.failOut {
		return nil, g.err
	}
	return g.out[from], nil
}

func (g graph) ListBacklinks(_ context.Context, _ domain.VaultID, to string) ([]domain.ResolvedLink, error) {
	if to == g.failIn {
		return nil, g.err
	}
	return g.in[to], nil
}

func createOutgoingLink(to string, role domain.LinkRole, label string) domain.ResolvedLink {
	return domain.ResolvedLink{
		Link: domain.Link{Role: role, Label: label},
		To:   to, ToVault: graphVault,
	}
}

func writtenIn(from string, role domain.LinkRole) domain.ResolvedLink {
	return domain.ResolvedLink{Link: domain.Link{Role: role}, From: from}
}

// pathLookup is a note lookup that returns every path except those marked unknown,
// and records the paths requested.
type pathLookup struct {
	err     error
	unknown string
	paths   []string
	calls   int
}

func (a *pathLookup) GetNotes(_ context.Context, _ domain.VaultID, paths []string) (map[string]domain.NoteRef, error) {
	if a.err != nil {
		return nil, a.err
	}
	a.paths = slices.Clone(paths)
	a.calls++
	out := map[string]domain.NoteRef{}
	for _, p := range paths {
		if p != a.unknown {
			out[p] = domain.NoteRef{Path: p}
		}
	}
	return out, nil
}

func showGraph(g graph, refs *pathLookup, focus string) (domain.NoteGraph, error) {
	return queryRelated(g, refs, focus, 1)
}

func queryRelated(g graph, refs *pathLookup, focus string, depth domain.RelationDepth) (domain.NoteGraph, error) {
	graphs, err := query.NewListRelatedNotes(g, refs).Execute(
		context.Background(), domain.Vault{ID: graphVault}, []string{focus}, depth)
	if err != nil {
		return domain.NoteGraph{}, err
	}
	if len(graphs) != 1 {
		return domain.NoteGraph{}, fmt.Errorf("%d graphs for one path, want 1", len(graphs))
	}
	return graphs[0], nil
}

// Siblings are the other children of a parent, and only of a parent. A child's
// children and a parent's own parents and jumps are not siblings, and each note
// shown is requested once.
func TestOnlyTheOtherChildrenOfAParentAreSiblings(t *testing.T) {
	t.Parallel()
	g := graph{
		out: map[string][]domain.ResolvedLink{
			"F.md": {
				createOutgoingLink("C.md", domain.RoleChild, ""),
				createOutgoingLink("P.md", domain.RoleParent, ""),
			},
			"C.md": {createOutgoingLink("G.md", domain.RoleChild, "")},
			"P.md": {
				createOutgoingLink("GP.md", domain.RoleParent, ""),
				createOutgoingLink("J.md", domain.RoleJump, ""),
				createOutgoingLink("S.md", domain.RoleChild, ""),
			},
		},
		in: map[string][]domain.ResolvedLink{
			"P.md": {writtenIn("F.md", domain.RoleParent)},
		},
	}
	refs := &pathLookup{}

	got, err := showGraph(g, refs, "F.md")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"child C.md", "parent P.md", "sibling S.md"}
	if relations := relationsOf(got); !slices.Equal(relations, want) {
		t.Errorf("got %v, want %v", relations, want)
	}
	if want := []string{"F.md", "C.md", "P.md", "S.md"}; !slices.Equal(refs.paths, want) {
		t.Errorf("the notes asked for are %v, want %v", refs.paths, want)
	}
}

// Whatever fails in finding the related notes is the answer.
func TestRelatedNotesThatCannotBeFoundReturnWhy(t *testing.T) {
	t.Parallel()
	boom := errors.New("the index would not answer")
	parentOfF := map[string][]domain.ResolvedLink{"F.md": {createOutgoingLink("P.md", domain.RoleParent, "")}}
	for name, c := range map[string]struct {
		g    graph
		refs *pathLookup
	}{
		"the links of the note": {
			g:    graph{failOut: "F.md", err: boom},
			refs: &pathLookup{},
		},
		"the links pointing at the note": {
			g:    graph{failIn: "F.md", err: boom},
			refs: &pathLookup{},
		},
		"the links of a parent": {
			g:    graph{out: parentOfF, failOut: "P.md", err: boom},
			refs: &pathLookup{},
		},
		"the notes themselves": {
			g:    graph{out: parentOfF},
			refs: &pathLookup{err: boom},
		},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := showGraph(c.g, c.refs, "F.md"); !errors.Is(err, boom) {
				t.Errorf("got %v", err)
			}
		})
	}
}

// A note unknown to the vault is the center of no related notes, regardless of
// which notes link to it.
func TestANoteTheVaultDoesNotKnowHasNoRelatedNotes(t *testing.T) {
	t.Parallel()
	g := graph{out: map[string][]domain.ResolvedLink{"F.md": {createOutgoingLink("C.md", domain.RoleChild, "")}}}

	got, err := showGraph(g, &pathLookup{unknown: "F.md"}, "F.md")
	if err != nil {
		t.Fatal(err)
	}
	if got.Focus.Path != "" || len(got.Related) != 0 {
		t.Errorf("got %+v", got)
	}
}

// The role of a link in another note is read from the other end, and an attachment has no relation.
func TestShowGraph_ALinkInAnotherNoteHasTheOppositeRole(t *testing.T) {
	t.Parallel()
	g := graph{
		out: map[string][]domain.ResolvedLink{
			"F.md":  {createOutgoingLink("P1.md", domain.RoleParent, "")},
			"P1.md": {createOutgoingLink("F.md", domain.RoleChild, "")},
		},
		in: map[string][]domain.ResolvedLink{
			"F.md": {
				writtenIn("W.md", domain.RoleRef),
				writtenIn("P1.md", domain.RoleChild),
				writtenIn("X.md", domain.RoleParent),
				writtenIn("J.md", domain.RoleJump),
				writtenIn("A.md", domain.RoleAttachment),
			},
			"P1.md": {writtenIn("F.md", domain.RoleParent)},
		},
	}

	got, err := showGraph(g, &pathLookup{}, "F.md")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"parent P1.md", "reference W.md", "child X.md", "jump J.md"}
	if relations := relationsOf(got); !slices.Equal(relations, want) {
		t.Errorf("got %v, want %v", relations, want)
	}
	if len(got.Connections) != 1 || got.Connections[0].AB == nil || got.Connections[0].BA == nil {
		t.Errorf("both ends name the edge and the line does not hold both records: %+v", got.Connections)
	}
}

// A relationship written twice at the same rank is drawn as the first one
// wrote it.
func TestTheFirstOfTwoEqualLinksIsTheOneGenerated(t *testing.T) {
	t.Parallel()
	for _, one := range []struct {
		role domain.LinkRole
		want string
	}{
		{domain.RoleChild, `F.md>C.md ab="first" ba=none`},
		{domain.RoleParent, `C.md>F.md ab=none ba="first"`},
	} {
		t.Run(string(one.role), func(t *testing.T) {
			g := graph{out: map[string][]domain.ResolvedLink{"F.md": {
				createOutgoingLink("C.md", one.role, "first"),
				createOutgoingLink("C.md", one.role, "second"),
			}}}

			got, err := showGraph(g, &pathLookup{}, "F.md")
			if err != nil {
				t.Fatal(err)
			}
			if lines := linesOf(got); !slices.Equal(lines, []string{one.want}) {
				t.Errorf("got %q, want %q", lines, one.want)
			}
		})
	}
}

func TestALineJoinsTwoNotesOfTheGraphInOneVault(t *testing.T) {
	t.Parallel()
	g := graph{out: map[string][]domain.ResolvedLink{
		"F.md": {createOutgoingLink("C.md", domain.RoleChild, ""), createOutgoingLink("F.md", domain.RoleJump, "")},
		"C.md": {
			createOutgoingLink("G.md", domain.RoleChild, ""),
			{Link: domain.Link{Role: domain.RoleParent}, To: "F.md", ToVault: "another vault"},
		},
	}}

	got, err := showGraph(g, &pathLookup{}, "F.md")
	if err != nil {
		t.Fatal(err)
	}
	if lines, want := linesOf(got), []string{`F.md>C.md ab="" ba=none`}; !slices.Equal(lines, want) {
		t.Errorf("got %q, want %q", lines, want)
	}
}

func (g graph) ListLinksOf(ctx context.Context, v domain.VaultID, paths []string) (map[string][]domain.ResolvedLink, error) {
	out := make(map[string][]domain.ResolvedLink, len(paths))
	for _, p := range paths {
		links, err := g.ListLinks(ctx, v, p)
		if err != nil {
			return nil, err
		}
		out[p] = links
	}
	return out, nil
}

func (g graph) ListBacklinksOf(ctx context.Context, v domain.VaultID, paths []string) (map[string][]domain.ResolvedLink, error) {
	out := make(map[string][]domain.ResolvedLink, len(paths))
	for _, p := range paths {
		links, err := g.ListBacklinks(ctx, v, p)
		if err != nil {
			return nil, err
		}
		out[p] = links
	}
	return out, nil
}
