package relevance_test

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-search-relevance/backend/domain/calibration"
	"github.com/jiva-studio/numen/plugins/tools-search-relevance/backend/usecase/calibrate"
	"github.com/jiva-studio/numen/plugins/tools-search-relevance/backend/usecase/relevance"
)

// goldenFixture is a sample vault and the calibration the core measured on it before that code moved into this
// plugin. Each title has its similarities to the passages of the other notes.
type goldenFixture struct {
	Name        string        `json:"name"`
	ChunkCount  int           `json:"chunkCount"`
	SourceCount int           `json:"sourceCount"`
	Titles      []goldenTitle `json:"titles"`
	Expected    struct {
		Outcome    string  `json:"outcome"`
		Floor      float64 `json:"floor"`
		Median     float64 `json:"median"`
		Spread     float64 `json:"spread"`
		Histogram  []int   `json:"histogram"`
		QueryCount int     `json:"queryCount"`
		ChunkCount int     `json:"chunkCount"`
	} `json:"expected"`
}

// goldenTitle has each similarity as a little-endian number of 16 bits, from 0 for -1 to 65535 for 1.
type goldenTitle struct {
	Path         string `json:"path"`
	Text         string `json:"text"`
	Similarities []byte `json:"similarities"`
}

func (g goldenTitle) getRow() []float64 {
	row := make([]float64, 0, len(g.Similarities)/2)
	for pair := range slices.Chunk(g.Similarities, 2) {
		row = append(row, float64(binary.LittleEndian.Uint16(pair))/32767.5-1)
	}
	return row
}

func readFixtures(t *testing.T) []goldenFixture {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join("testdata", "*.json"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no golden fixture in testdata: %v", err)
	}
	fixtures := make([]goldenFixture, 0, len(paths))
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var fixture goldenFixture
		if err := json.Unmarshal(raw, &fixture); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		fixtures = append(fixtures, fixture)
	}
	return fixtures
}

// tolerance is above the rounding of the similarities to 16 bits.
const tolerance = 1e-4

func newGoldenVault(fixture goldenFixture) vaultStub {
	vault := newVaultStub(0)
	vault.search.ChunkCount, vault.search.SourceCount = fixture.ChunkCount, fixture.SourceCount
	vault.notes.Refs = nil
	rows := map[string][]float64{}
	for _, title := range fixture.Titles {
		vault.notes.Refs = append(vault.notes.Refs, domain.NoteRef{Path: title.Path, Title: title.Text})
		rows[title.Path] = title.getRow()
	}
	vault.search.GetRow = func(query host.SimilarityQuery) []float64 { return rows[query.Path] }
	return vault
}

func TestTheSamplesOfTheCoreGiveTheSameFloorInThePlugin(t *testing.T) {
	for _, fixture := range readFixtures(t) {
		t.Run(fixture.Name, func(t *testing.T) {
			vault := newGoldenVault(fixture)
			state, err := vault.search.GetEmbeddingState(t.Context())
			if err != nil {
				t.Fatal(err)
			}

			outcome, got, err := calibrate.NewCalibrator(newClock()).Calibrate(t.Context(), vault.search, vault.notes, state)
			if err != nil {
				t.Fatal(err)
			}
			want := fixture.Expected
			if want.Outcome == "too-few" {
				if outcome != calibration.TooFew {
					t.Fatalf("outcome %v, want TooFew", outcome)
				}
				return
			}
			if outcome != calibration.Calibrated {
				t.Fatalf("outcome %v, want Calibrated", outcome)
			}
			if math.Abs(got.Floor-want.Floor) > tolerance || math.Abs(got.Median-want.Median) > tolerance ||
				math.Abs(got.Spread-want.Spread) > tolerance {
				t.Errorf("floor %v median %v spread %v, want %v, %v and %v",
					got.Floor, got.Median, got.Spread, want.Floor, want.Median, want.Spread)
			}
			if !slices.Equal(got.Histogram, want.Histogram) {
				t.Errorf("histogram %v, want %v", got.Histogram, want.Histogram)
			}
			if got.QueryCount != want.QueryCount || got.ChunkCount != want.ChunkCount {
				t.Errorf("measured %d queries against %d passages, want %d against %d",
					got.QueryCount, got.ChunkCount, want.QueryCount, want.ChunkCount)
			}
		})
	}
}

func TestTheFloorOfTheCoreIsStoredByTheFloorsOfThePlugin(t *testing.T) {
	for _, fixture := range readFixtures(t) {
		if fixture.Expected.Outcome == "too-few" {
			continue
		}
		t.Run(fixture.Name, func(t *testing.T) {
			vault := newGoldenVault(fixture)
			floors := relevance.New(newHost(func(domain.VaultID) vaultStub { return vault }), calibrate.NewCalibrator(newClock()))

			outcome, state, err := floors.Calibrate(t.Context(), "")
			if err != nil || outcome != calibration.Calibrated {
				t.Fatalf("got %v, %v", outcome, err)
			}
			stored, found := vault.search.GetStoredFloor(modelRecipe)
			if !found || math.Abs(stored-fixture.Expected.Floor) > tolerance {
				t.Errorf("the host stores %v (%v), want %v", stored, found, fixture.Expected.Floor)
			}
			if state.Source != relevance.SourceCalibrated || math.Abs(state.Floor-fixture.Expected.Floor) > tolerance {
				t.Errorf("state %+v, want the calibrated floor %v", state, fixture.Expected.Floor)
			}
		})
	}
}
