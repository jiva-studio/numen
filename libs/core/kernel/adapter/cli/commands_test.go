package cli_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/cli"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/none"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchsource"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vaultreading"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/work"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/embedchunks"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note/query"
	vaults "github.com/jiva-studio/numen/libs/core/kernel/usecase/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vault/check"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vault/registry"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/sourcefake"
)

var errRefused = errors.New("rejected on purpose")

type refusingWriter struct{}

func (refusingWriter) Write([]byte) (int, error) { return 0, errRefused }

func getNotebook() domain.Vault {
	return domain.Vault{ID: "vlt-01", Name: "notebook", Path: "/nowhere/notebook"}
}

func runWithDeps(deps stubSession, args ...string) (string, error) {
	var out bytes.Buffer
	err := cli.Run(context.Background(), &out, io.Discard, args, func(cli.Locations) cli.Session { return deps.session() })
	return out.String(), err
}

func createVaultList(target domain.Vault) func() (cli.Vaults, error) {
	return func() (cli.Vaults, error) {
		return vaultParts{ports: portsOfSingle(singleVaultList{target})}.build(), nil
	}
}

// failingLinkQueries answers every question about links with an error.
type failingLinkQueries struct{}

func (failingLinkQueries) ListLinks(context.Context, domain.VaultID, string) ([]domain.ResolvedLink, error) {
	return nil, errRefused
}

func (failingLinkQueries) ListBacklinks(context.Context, domain.VaultID, string) ([]domain.ResolvedLink, error) {
	return nil, errRefused
}

func (failingLinkQueries) ResolveLinks(context.Context, domain.VaultID, string, []string) (map[string]domain.ResolvedLink, error) {
	return nil, errRefused
}

func createLinkDeps(links, backlinks []domain.ResolvedLink) stubSession {
	return stubSession{
		Vaults: createVaultList(getNotebook()),
		Indexed: func(context.Context, cli.IndexOptions) (cli.IndexRun, error) {
			return cli.IndexRun{Links: query.NewShowLinksByName(singleVaultList{getNotebook()}, query.NewShowLinks(fixedLinkQueries{links: links, backlinks: backlinks}))}, nil
		},
	}
}

func newResolvedLink(role domain.LinkRole, scheme, value, to string) domain.ResolvedLink {
	return domain.ResolvedLink{
		Link: domain.Link{Target: domain.Address{Scheme: scheme, Value: value}, Role: role},
		From: "Bees.md",
		To:   to,
	}
}

func TestLinksReturnsWhatWentWrong(t *testing.T) {
	t.Parallel()
	for name, provided := range map[string]stubSession{
		"the list of vaults cannot be opened": {
			Indexed: func(context.Context, cli.IndexOptions) (cli.IndexRun, error) {
				return cli.IndexRun{Links: query.NewShowLinksByName(brokenVaultList{}, query.NewShowLinks(fixedLinkQueries{}))}, nil
			},
		},
		"the links cannot be opened": {
			Vaults:  createVaultList(getNotebook()),
			Indexed: func(context.Context, cli.IndexOptions) (cli.IndexRun, error) { return cli.IndexRun{}, errRefused },
		},
		"the index cannot say what a note points at": {
			Vaults: createVaultList(getNotebook()),
			Indexed: func(context.Context, cli.IndexOptions) (cli.IndexRun, error) {
				return cli.IndexRun{Links: query.NewShowLinksByName(singleVaultList{getNotebook()}, query.NewShowLinks(failingLinkQueries{}))}, nil
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			out, err := runWithDeps(provided, "links", "notebook", "Bees.md")
			if !errors.Is(err, errRefused) {
				t.Errorf("links answered %v", err)
			}
			if out != "" {
				t.Errorf("links said something before it failed:\n%s", out)
			}
		})
	}
}

func TestLinksWithoutAVaultAndANoteReturnsHowToAsk(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"links"}, {"links", "notebook"}, {"links", "notebook", "a.md", "b.md"}} {
		_, err := runWithDeps(createLinkDeps(nil, nil), args...)
		if err == nil || !strings.Contains(err.Error(), "usage: numen links <vault> <note>") {
			t.Errorf("%v answered %v", args, err)
		}
	}
}

func TestLinksReturnsWhichDirectionsAreEmpty(t *testing.T) {
	t.Parallel()
	links := []domain.ResolvedLink{newResolvedLink(domain.RoleChild, domain.SchemeName, "Hives", "Hives.md")}
	pointed := []domain.ResolvedLink{newResolvedLink(domain.RoleRef, domain.SchemeName, "Bees", "Bees.md")}
	pointed[0].From = "Honey.md"

	for name, c := range map[string]struct {
		links, backlinks []domain.ResolvedLink
		want             string
	}{
		"neither":   {nil, nil, "no links either way\n"},
		"out only":  {links, nil, "points at:\n  child      Hives.md\n"},
		"in only":   {nil, pointed, "pointed at by:\n  ref        Honey.md\n"},
		"both ways": {links, pointed, "points at:\n  child      Hives.md\npointed at by:\n  ref        Honey.md\n"},
	} {
		out, err := runWithDeps(createLinkDeps(c.links, c.backlinks), "links", "notebook", "Bees.md")
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if out != c.want {
			t.Errorf("%s: links said\n%q\nwant\n%q", name, out, c.want)
		}
	}
}

func TestLinksDescribesWhereEachLinkGoes(t *testing.T) {
	t.Parallel()
	ambiguous := newResolvedLink(domain.RoleChild, domain.SchemeName, "Hives", "Hives.md")
	ambiguous.IsAmbiguous = true
	crossed := newResolvedLink(domain.RoleChild, domain.SchemeName, "Hives", "Hives.md")
	crossed.ToVault = "vlt-02"
	home := newResolvedLink(domain.RoleChild, domain.SchemeName, "Hives", "Hives.md")
	home.ToVault = getNotebook().ID
	refLink := newResolvedLink(domain.RoleRef, domain.SchemeName, "Hives", "Hives.md")
	refLink.Type = "kin"
	reasoned := newResolvedLink(domain.RoleRef, domain.SchemeName, "Hives", "Hives.md")
	reasoned.Note = "they share a queen"
	both := newResolvedLink(domain.RoleRef, domain.SchemeName, "Hives", "Hives.md")
	both.Type, both.Note = "kin", "they share a queen"

	for name, c := range map[string]struct {
		link domain.ResolvedLink
		want string
	}{
		"a name nothing answers to": {
			newResolvedLink(domain.RoleRef, domain.SchemeName, "Ghost", ""),
			"ref        Ghost  (nothing by that name)",
		},
		"a note no connected vault holds": {
			newResolvedLink(domain.RoleRef, domain.SchemeNote, "abc", ""),
			"ref        note://abc  (no connected vault holds this note)",
		},
		"an address of another kind": {
			newResolvedLink(domain.RoleRef, domain.SchemeAsset, "bee.png", ""),
			"ref        asset://bee.png",
		},
		"a name that resolved":               {newResolvedLink(domain.RoleChild, domain.SchemeName, "Hives", "Hives.md"), "child      Hives.md"},
		"a note address that resolved":       {newResolvedLink(domain.RoleChild, domain.SchemeNote, "abc", "Hives.md"), "child      Hives.md"},
		"an asset address that resolved":     {newResolvedLink(domain.RoleChild, domain.SchemeAsset, "bee.png", "bee.png"), "child      bee.png"},
		"a name several notes answer to":     {ambiguous, "child      Hives.md  (several notes answer to that name)"},
		"a note in another vault":            {crossed, "child      Hives.md  (in another vault: vlt-02)"},
		"a note in the vault it was written": {home, "child      Hives.md"},
		"a type":                             {refLink, "ref        Hives.md  [kin]"},
		"a reason":                           {reasoned, "ref        Hives.md  — they share a queen"},
		"a type and a reason":                {both, "ref        Hives.md  [kin]  — they share a queen"},
	} {
		out, err := runWithDeps(createLinkDeps([]domain.ResolvedLink{c.link}, nil), "links", "notebook", "Bees.md")
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if want := "points at:\n  " + c.want + "\n"; out != want {
			t.Errorf("%s: links said\n%q\nwant\n%q", name, out, want)
		}
	}
}

// fixedProblemQueries answers the two stored questions with what the test wrote down.
type fixedProblemQueries struct{ parse, unreadable []domain.VaultProblem }

func (p fixedProblemQueries) ListParseProblems(context.Context, domain.VaultID) ([]domain.VaultProblem, error) {
	return p.parse, nil
}

func (p fixedProblemQueries) GetUnreadable(context.Context, domain.VaultID) ([]domain.VaultProblem, error) {
	return p.unreadable, nil
}

func (fixedProblemQueries) GetAmbiguousLinks(context.Context, domain.VaultID) ([]domain.AmbiguousLink, error) {
	return nil, nil
}

func (fixedProblemQueries) GetDanglingLinks(context.Context, domain.VaultID) ([]domain.ResolvedLink, error) {
	return nil, nil
}

func problemsDeps(queries check.ProblemQueries) stubSession {
	return stubSession{
		Vaults: createVaultList(getNotebook()),
		Indexed: func(context.Context, cli.IndexOptions) (cli.IndexRun, error) {
			return cli.IndexRun{Problems: vaults.NewGetProblemsByName(singleVaultList{getNotebook()}, vaults.NewGetProblems(check.CreateStandard(queries)))}, nil
		},
	}
}

func TestProblemsNamesTheChecksItRuns(t *testing.T) {
	t.Parallel()
	provided := problemsDeps(fixedProblemQueries{
		parse:      []domain.VaultProblem{{Path: "a.md", Detail: "no role"}},
		unreadable: []domain.VaultProblem{{Path: "b.md", Detail: "bad yaml"}},
	})

	for name, c := range map[string]struct {
		args []string
		want string
	}{
		"every loud check": {
			[]string{"problems", "notebook"},
			"a.md\n  parse: no role\nb.md\n  frontmatter: the frontmatter is not YAML, so nothing may be written here: bad yaml\n",
		},
		"the first one named": {
			[]string{"problems", "notebook", "parse"},
			"a.md\n  parse: no role\n",
		},
		"the second one named": {
			[]string{"problems", "notebook", "frontmatter"},
			"b.md\n  frontmatter: the frontmatter is not YAML, so nothing may be written here: bad yaml\n",
		},
		"two named, the later first": {
			[]string{"problems", "notebook", "ambiguous", "frontmatter"},
			"b.md\n  frontmatter: the frontmatter is not YAML, so nothing may be written here: bad yaml\n",
		},
		"two named, the later one the only that finds anything": {
			[]string{"problems", "notebook", "dangling", "parse"},
			"a.md\n  parse: no role\n",
		},
		"one that finds nothing": {
			[]string{"problems", "notebook", "dangling"},
			"nothing to report\n",
		},
	} {
		out, err := runWithDeps(provided, c.args...)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if out != c.want {
			t.Errorf("%s: problems said\n%q\nwant\n%q", name, out, c.want)
		}
	}
}

func TestProblemsNeedsAVault(t *testing.T) {
	t.Parallel()
	_, err := runWithDeps(problemsDeps(fixedProblemQueries{}), "problems")
	if err == nil || !strings.Contains(err.Error(), "usage: numen problems <vault>") {
		t.Errorf("problems with no vault answered %v", err)
	}
}

func TestProblemsReturnsTheWriteErrorWithOrWithoutFindings(t *testing.T) {
	t.Parallel()
	provided := problemsDeps(fixedProblemQueries{
		parse: []domain.VaultProblem{{Path: "a.md", Detail: "no role"}},
	})
	for _, check := range []string{"parse", "dangling"} {
		err := cli.Run(t.Context(), refusingWriter{}, io.Discard, []string{"problems", "notebook", check},
			func(cli.Locations) cli.Session { return provided.session() })
		if !errors.Is(err, errRefused) {
			t.Errorf("problems %s returned %v, want the write error", check, err)
		}
	}
}

func TestProblemsReturnsWhatWentWrong(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		input stubSession
		args  []string
	}{
		"the list of vaults cannot be opened": {
			stubSession{Indexed: func(context.Context, cli.IndexOptions) (cli.IndexRun, error) {
				problems := vaults.NewGetProblems(check.CreateStandard(fixedProblemQueries{}))
				return cli.IndexRun{Problems: vaults.NewGetProblemsByName(brokenVaultList{}, problems)}, nil
			}},
			[]string{"problems", "notebook"},
		},
		"the problems cannot be opened": {
			stubSession{
				Vaults:  createVaultList(getNotebook()),
				Indexed: func(context.Context, cli.IndexOptions) (cli.IndexRun, error) { return cli.IndexRun{}, errRefused },
			},
			[]string{"problems", "notebook"},
		},
		"a check is not one there is": {
			problemsDeps(fixedProblemQueries{}),
			[]string{"problems", "notebook", "nonsense"},
		},
	} {
		out, err := runWithDeps(c.input, c.args...)
		if err == nil {
			t.Errorf("%s: problems succeeded", name)
		}
		if out != "" {
			t.Errorf("%s: problems said something before it failed:\n%s", name, out)
		}
	}
	if _, err := runWithDeps(stubSession{Indexed: func(context.Context, cli.IndexOptions) (cli.IndexRun, error) {
		return cli.IndexRun{Problems: vaults.NewGetProblemsByName(brokenVaultList{}, vaults.NewGetProblems(check.CreateStandard(fixedProblemQueries{})))}, nil
	}},
		"problems", "notebook"); !errors.Is(err, errRefused) {
		t.Errorf("the rejection was lost: %v", err)
	}
}

func TestACommandProducesBackWhatItOpened(t *testing.T) {
	t.Parallel()
	closed := 0
	provided := createLinkDeps(nil, nil)
	provided.closes = &closeList{}
	provided.Indexed = func(context.Context, cli.IndexOptions) (cli.IndexRun, error) {
		provided.closes.add(func() error { closed++; return nil })
		return cli.IndexRun{
			Links: query.NewShowLinksByName(singleVaultList{getNotebook()}, query.NewShowLinks(fixedLinkQueries{})),
		}, nil
	}
	if _, err := runWithDeps(provided, "links", "notebook", "Bees.md"); err != nil {
		t.Fatal(err)
	}
	if closed != 1 {
		t.Errorf("what the session opened was closed %d times", closed)
	}
}

// A vault the list cannot find is reported with the list's own reason intact.
func TestAVaultTheListCannotReadKeepsTheReason(t *testing.T) {
	t.Parallel()
	provided := stubSession{
		Vaults: func() (cli.Vaults, error) {
			return vaultParts{ports: brokenVaultList{}.ports()}.build(), nil
		},
		Indexed: func(context.Context, cli.IndexOptions) (cli.IndexRun, error) {
			return cli.IndexRun{Links: query.NewShowLinksByName(brokenVaultList{}, query.NewShowLinks(fixedLinkQueries{}))}, nil
		},
	}
	_, err := runWithDeps(provided, "links", "notebook", "Bees.md")
	if !errors.Is(err, errRefused) {
		t.Errorf("the list's reason was lost: %v", err)
	}
	if err == nil || !strings.Contains(err.Error(), "numen vault add notebook") {
		t.Errorf("the answer does not say what to do: %v", err)
	}
}

type brokenVaultList struct{ singleVaultList }

func (b brokenVaultList) ports() registry.Ports {
	return registry.Ports{Vaults: b, Lookup: b, Saver: b, Remover: b, Recorder: b, Last: b}
}

func (brokenVaultList) FindVault(string) (domain.Vault, bool, error) {
	return domain.Vault{}, false, errRefused
}

func TestAMistypedFlagIsAnErrorAndNothingElse(t *testing.T) {
	// Not parallel: the standard flag package reports on the process's stderr.
	file, err := os.Create(filepath.Join(t.TempDir(), "stderr"))
	if err != nil {
		t.Fatal(err)
	}
	was := os.Stderr
	os.Stderr = file
	t.Cleanup(func() { os.Stderr = was })
	testsupport.CloseAfter(t, file)

	wasOpened := false
	var out bytes.Buffer
	runErr := cli.Run(t.Context(), &out, io.Discard, []string{"--no-such-flag", "help"},
		func(cli.Locations) cli.Session { wasOpened = true; return stubSession{}.session() })

	if runErr == nil {
		t.Error("a flag nobody knows was accepted")
	}
	if wasOpened {
		t.Error("an installation was opened for a command line that did not parse")
	}
	for _, args := range [][]string{
		{"chat", "--no-such-flag", "hello"},
		{"identity", "restore", "--no-such-flag"},
	} {
		if _, err := runWithDeps(stubSession{}, args...); err == nil || !strings.Contains(err.Error(), "usage: numen "+args[0]) {
			t.Errorf("%v returned %v, want its usage", args, err)
		}
	}
	response, readErr := os.ReadFile(file.Name())
	if readErr != nil {
		t.Fatal(readErr)
	}
	if len(response) != 0 {
		t.Errorf("the flag package wrote to the terminal:\n%s", response)
	}
}

func TestEveryLocationIsHandedToTheOpener(t *testing.T) {
	t.Parallel()
	var got cli.Locations
	var out bytes.Buffer
	err := cli.Run(t.Context(), &out, io.Discard,
		[]string{"--index", "i.db", "--registry", "r.json", "--service-dir", ".mine", "--socket", "app.sock", "--safe-mode", "help"},
		func(where cli.Locations) cli.Session { got = where; return stubSession{}.session() })
	if err != nil {
		t.Fatal(err)
	}
	want := cli.Locations{Index: "i.db", Registry: "r.json", ServiceDir: ".mine", Socket: "app.sock", SafeMode: true}
	if got != want {
		t.Errorf("the opener was handed %+v", got)
	}
}

func TestHelpListsBuiltInCommandsAndOmitsEmptyGroups(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"help"}, {"--", "-h"}, {"--", "--help"}} {
		out, err := runWithDeps(stubSession{}, args...)
		if err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		for _, line := range []string{
			"numen scan <vault> [--rebuild-index]",
			"--rebuild-index reads every file again",
			"numen chat [--row <connection>] <text>",
			"numen problems <vault> [<check>...]",
			"numen identity create",
			"numen identity restore [--mark <mark>]",
			"numen identity show",
			"numen identity devices",
		} {
			if !strings.Contains(out, line) {
				t.Errorf("%v omitted %q from help", args, line)
			}
		}
		if strings.Contains(out, "commands of the plugins:") || strings.Contains(out, "shared commands, run by the handler of a plugin:") {
			t.Errorf("%v listed an empty group: %q", args, out)
		}
	}
}

func TestHelpReturnsTheWriteError(t *testing.T) {
	t.Parallel()
	err := cli.Run(t.Context(), refusingWriter{}, io.Discard, []string{"help"},
		func(cli.Locations) cli.Session { return stubSession{}.session() })
	if !errors.Is(err, errRefused) {
		t.Errorf("help returned %v, want the write error", err)
	}
}

func TestAFlagMistypedAfterTheCommandIsAnError(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{
		{"vault", "add", "--no-such-flag"},
		{"vault", "add", "somewhere", "--no-such-flag"},
		{"vault", "erase", "--no-such-flag"},
		{"vault", "erase", "notebook", "--no-such-flag"},
	} {
		_, err := runWithDeps(stubSession{Vaults: createVaultList(getNotebook())}, args...)
		if err == nil || !strings.Contains(err.Error(), "no-such-flag") {
			t.Errorf("%v answered %v", args, err)
		}
	}
}

func TestDescribeSources(t *testing.T) {
	t.Parallel()
	base := vaultreading.IndexResult{Seen: 5, Extracted: 3, Unchanged: 2, Chunks: 40}
	for name, c := range map[string]struct {
		unreadable, vanished int
		want                 string
	}{
		"all read":        {0, 0, "5 sources: 3 read, 2 unchanged, 40 chunks"},
		"one unreadable":  {1, 0, "5 sources: 3 read, 2 unchanged, 40 chunks, 1 could not be read"},
		"one vanished":    {0, 1, "5 sources: 3 read, 2 unchanged, 40 chunks, 1 gone before they could be read"},
		"several of each": {2, 3, "5 sources: 3 read, 2 unchanged, 40 chunks, 2 could not be read, 3 gone before they could be read"},
	} {
		r := base
		r.Unreadable, r.Vanished = c.unreadable, c.vanished
		if got := cli.DescribeSources(r); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// constantEmbedder answers every text with one direction.
type constantEmbedder struct{}

const width = 1024

func (constantEmbedder) Describe() searchsource.Description {
	return searchsource.Description{Name: "test", Width: width, SourceRecipe: "mean"}
}

func (constantEmbedder) Embed(_ context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i := range out {
		out[i] = make([]float32, width)
		out[i][0] = 1
	}
	return out, nil
}

func (constantEmbedder) Close() error { return nil }

// scanFixture is a scan of a vault on a real index, with what the test chooses to
// put in place of an installation's model.
type scanFixture struct {
	embedder   sourcefake.Embedder
	unembedded error
	summary    error
	rebuilt    bool
	now        func() time.Time
}

func (s *scanFixture) deps(t *testing.T, target domain.Vault) stubSession {
	t.Helper()
	indexPath := filepath.Join(t.TempDir(), "index.db")
	closes := &closeList{}
	return stubSession{
		Vaults: createVaultList(target),
		closes: closes,
		Indexed: func(ctx context.Context, options cli.IndexOptions) (cli.IndexRun, error) {
			s.rebuilt = options.Rebuild
			db, err := index.Open(ctx, indexPath)
			if err != nil {
				return cli.IndexRun{}, err
			}
			closes.add(db.Close)
			readerOptions := vaultconfig.Options{}
			readers := vaultreader.Readers{Options: readerOptions}
			notes := indexing.NewScan(readers, db.Vaults().Repository(), db.Notes().Repository(), db.Notes().Queries(), db.Maintenance(), db.Chunks().Sources())
			books := indexing.NewIndex(indexing.IndexDeps{
				Readers: readers, Sources: db.Chunks().Sources(), Records: db.Chunks().Sources(), Backlog: db.Chunks().Sources(), Lookup: db.Chunks().Sources(),
				Texts: testsupport.Texts{Readers: readers},
			})
			embed := embedchunks.NewEmbed(readers, db.Chunks().Sources(), db.Chunks().Sources(), testsupport.FreeIndexClaim{}, nil, none.SearchSource{})
			if s.embedder != nil {
				if err := db.Chunks().VectorIndex().FitVectors(ctx, width, s.embedder.Describe().Recipe(), "test model"); err != nil {
					return cli.IndexRun{}, err
				}
				embed = embedchunks.NewEmbed(readers, db.Chunks().Sources(), db.Chunks().Sources(), testsupport.FreeIndexClaim{}, nil, sourcefake.Wrap(s.embedder))
			}
			read := indexing.NewReadWholeVaultByName(singleVaultList{target}, preparingRead(indexing.NewReadWholeVault(notes, books, embed.EmbedWithProgress)))
			read.Unembedded = s.unembedded
			return cli.IndexRun{Scan: cli.Scan{
				Scan: indexing.NewScanVault(read, refusingSummaries{VaultSummaries: db.Notes().Queries(), err: s.summary}),
				Now:  s.now,
			}}, nil
		},
	}
}

func createNoteVault(t *testing.T) domain.Vault {
	t.Helper()
	return vaulttest.NewVault(t, map[string]string{"Bees.md": "# Bees\n\nBees make honey.\n"})
}

func TestScanReportsTheNotesItIndexed(t *testing.T) {
	t.Parallel()
	target := createNoteVault(t)
	s := &scanFixture{unembedded: errors.New("no model here")}
	out, err := runWithDeps(s.deps(t, target), "scan", target.Name)
	if err != nil {
		t.Fatal(err)
	}
	if want := "not embedding " + target.Name + ": no model here\n"; !strings.HasPrefix(out, want) {
		t.Errorf("scan did not say why no vectors are made:\n%q", out)
	}
	for _, want := range []string{"  1 indexed\r", "index now holds 1 notes and 1 headings\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("scan did not say %q:\n%q", want, out)
		}
	}
	for _, not := range []string{"sources:", "embedded", "vectors made", "extracting "} {
		if strings.Contains(out, not) {
			t.Errorf("scan of one note and no model said %q:\n%q", not, out)
		}
	}
	if s.rebuilt {
		t.Error("a scan with no flag rebuilt the index")
	}
}

func TestScanReportsElapsedTimeRoundedToMilliseconds(t *testing.T) {
	t.Parallel()
	target := createNoteVault(t)
	clock := testsupport.NewClock()
	s := &scanFixture{now: func() time.Time { return clock.Advance(1234567 * time.Microsecond) }}
	out, err := runWithDeps(s.deps(t, target), "scan", target.Name)
	if err != nil {
		t.Fatal(err)
	}
	if want := "index now holds 1 notes and 1 headings, in 1.235s\n"; !strings.HasSuffix(out, want) {
		t.Errorf("scan printed %q, want it to end with %q", out, want)
	}
}

func TestScanReportsTheVectorsItMade(t *testing.T) {
	t.Parallel()
	target := createNoteVault(t)
	s := &scanFixture{embedder: constantEmbedder{}}
	out, err := runWithDeps(s.deps(t, target), "scan", target.Name)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"  1 embedded\r", "1 vectors made\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("scan did not say %q:\n%q", want, out)
		}
	}
	if strings.Contains(out, "not embedding") {
		t.Errorf("scan said no vectors were made while it made them:\n%q", out)
	}
}

func TestScanReportsTheBooksItRead(t *testing.T) {
	t.Parallel()
	target := vaulttest.NewVault(t, nil)
	vaulttest.WriteBook(t, target.Path, "bee.epub")
	s := &scanFixture{}
	out, err := runWithDeps(s.deps(t, target), "scan", target.Name)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"  cutting bee.epub\r", "1 sources: 1 read, 0 unchanged, "} {
		if !strings.Contains(out, want) {
			t.Errorf("scan did not say %q:\n%q", want, out)
		}
	}
	if strings.Contains(out, "cutting \r") {
		t.Errorf("scan named a book when none was open:\n%q", out)
	}
}

func TestScan_RebuildsIndexWithRebuildFlag(t *testing.T) {
	t.Parallel()
	target := createNoteVault(t)
	s := &scanFixture{}
	for _, args := range [][]string{
		{"scan", target.Name, "--rebuild-index"},
		{"scan", "--rebuild-index", target.Name},
	} {
		s.rebuilt = false
		if _, err := runWithDeps(s.deps(t, target), args...); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		if !s.rebuilt {
			t.Errorf("%v did not rebuild the index", args)
		}
	}
}

func TestScanReturnsWhatWentWrong(t *testing.T) {
	t.Parallel()
	target := createNoteVault(t)

	opening := (&scanFixture{}).deps(t, target)
	opening.Indexed = func(context.Context, cli.IndexOptions) (cli.IndexRun, error) { return cli.IndexRun{}, errRefused }
	if _, err := runWithDeps(opening, "scan", target.Name); !errors.Is(err, errRefused) {
		t.Errorf("a scan that cannot open answered %v", err)
	}

	summing := &scanFixture{summary: errRefused}
	out, err := runWithDeps(summing.deps(t, target), "scan", target.Name)
	if !errors.Is(err, errRefused) {
		t.Errorf("a scan that cannot count answered %v", err)
	}
	if strings.Contains(out, "index now holds") {
		t.Errorf("scan reported a count it did not have:\n%q", out)
	}

	removed := domain.Vault{ID: target.ID, Name: target.Name, Path: filepath.Join(t.TempDir(), "not-there")}
	if _, err := runWithDeps((&scanFixture{}).deps(t, removed), "scan", removed.Name); err == nil {
		t.Error("a scan of a folder that is not there succeeded")
	}
}

// failing is a model that answers nothing.
type failing struct{ constantEmbedder }

func (failing) Embed(context.Context, []string) ([][]float32, error) { return nil, errRefused }

func TestScanReturnsWhyTheVectorsWereNotMade(t *testing.T) {
	t.Parallel()
	target := createNoteVault(t)
	s := &scanFixture{embedder: failing{}}
	out, err := runWithDeps(s.deps(t, target), "scan", target.Name)
	if !errors.Is(err, errRefused) {
		t.Errorf("a scan whose model failed answered %v", err)
	}
	if strings.Contains(out, "index now holds") {
		t.Errorf("scan reported a count after it failed:\n%q", out)
	}
}

func TestScanNeedsExactlyOneVault(t *testing.T) {
	t.Parallel()
	target := createNoteVault(t)
	for _, args := range [][]string{{"scan"}, {"scan", target.Name, "other"}, {"scan", "--rebuild-index"}} {
		_, err := runWithDeps((&scanFixture{}).deps(t, target), args...)
		if err == nil || !strings.Contains(err.Error(), "usage: numen scan <vault> [--rebuild-index]") {
			t.Errorf("%v answered %v", args, err)
		}
	}
}

// refusingSummaries counts what the index holds, or fails with err when it is set.
type refusingSummaries struct {
	indexing.VaultSummaries
	err error
}

func (r refusingSummaries) GetSummary(ctx context.Context, vaultID domain.VaultID) (domain.VaultSummary, error) {
	if r.err != nil {
		return domain.VaultSummary{}, r.err
	}
	return r.VaultSummaries.GetSummary(ctx, vaultID)
}

func TestScanReadsEverySourceOfAVaultOfANoteAPdfAndARecording(t *testing.T) {
	t.Parallel()
	target := vaulttest.NewVault(t, map[string]string{
		"lectures.md":        "# Lectures\n\nA note about the talks.\n",
		"tidal-mills.md":     "%BOOK\nA tidal mill stored seawater behind a sluice gate.\n",
		"books/flywheel.pdf": "%PDF-1.4\nA flywheel keeps energy in a rotor.\n",
	})
	vaulttest.WriteBook(t, target.Path, "talks/lecture.wav")
	s := &scanFixture{}
	out, err := runWithDeps(s.deps(t, target), "scan", target.Name)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"3 sources: 3 read, 0 unchanged, ", "index now holds 2 notes",
		"  cutting books/flywheel.pdf\r", "  cutting talks/lecture.wav\r", "  cutting tidal-mills.md\r",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("scan did not say %q:\n%q", want, out)
		}
	}
}

// What the background work of a run failed at is reported beside the answer of the command. It is a warning:
// the command succeeded.
func TestAFailedBackgroundTaskIsAWarningAndKeepsTheExitCode(t *testing.T) {
	t.Parallel()
	provided := stubSession{failed: []work.Task{
		{ID: "thumbnails", PluginName: "Thumbnails", Title: "Make thumbnails", Error: "no space left"},
		{ID: "scan", Title: "Scan", Count: 3, Total: 10},
	}}

	out, stderr, err := runWithStderr(t, provided, "help")
	if err != nil {
		t.Fatalf("a failed background task failed the command: %v", err)
	}
	if !strings.Contains(out, "usage:") {
		t.Errorf("the command did not answer:\n%s", out)
	}
	if want := "numen: warning: Thumbnails: Make thumbnails: no space left\n"; stderr != want {
		t.Errorf("the warning was %q, want %q", stderr, want)
	}
}

func TestAFailedTaskOfAPluginIsWarnedAboutInItsEnglishSentences(t *testing.T) {
	t.Parallel()
	provided, declared := createSharedCommandDeps()
	declared.english = map[string]manifest.EnglishTexts{
		"org.example.scans": {"task.read": "Reading {file}", "task.unreadable": "{file} has no pages"},
	}
	provided.failed = []work.Task{{
		ID: "scan", PluginID: "org.example.scans", PluginName: "Scans",
		Title: "task.read", Error: "task.unreadable", Params: map[string]string{"file": "mill.pdf"},
	}}

	_, stderr, err := runWithStderr(t, provided, "help")

	if want := "numen: warning: Scans: Reading mill.pdf: mill.pdf has no pages\n"; err != nil || stderr != want {
		t.Errorf("the warning was %q (%v), want %q", stderr, err, want)
	}
}

func TestAFailedTaskOfTheCoreIsWarnedAboutInItsEnglishSentences(t *testing.T) {
	t.Parallel()
	provided := stubSession{failed: []work.Task{{
		ID: "import", PluginName: "Scans", Title: "task.importFiles", Error: "task.importFiles.moreFailed",
		Params: map[string]string{"names": "mill.pdf", "count": "2"},
	}}}

	_, stderr, err := runWithStderr(t, provided, "help")

	if want := "numen: warning: Scans: Import files: Not copied: mill.pdf and 2 more\n"; err != nil || stderr != want {
		t.Errorf("the warning was %q (%v), want %q", stderr, err, want)
	}
}

func TestAFailureToCloseWhatTheRunOpenedFailsTheRun(t *testing.T) {
	t.Parallel()
	closes := &closeList{}
	closes.add(func() error { return errRefused })

	_, err := runWithDeps(stubSession{closes: closes}, "help")
	if !errors.Is(err, errRefused) {
		t.Errorf("the failure to close answered %v", err)
	}
}
