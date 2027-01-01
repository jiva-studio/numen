package slip39_test

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/identity/slip39"
)

const vectorPassphrase = "TREZOR"

type vector struct {
	Title     string
	Mnemonics []string
	Secret    string
}

var loadVectors = sync.OnceValues(func() ([]vector, error) {
	raw, err := os.ReadFile("testdata/vectors.json")
	if err != nil {
		return nil, err
	}
	var rows [][]json.RawMessage
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, err
	}
	vectors := make([]vector, 0, len(rows))
	for i, row := range rows {
		if len(row) < 3 {
			return nil, fmt.Errorf("row %d has %d columns, want at least 3", i, len(row))
		}
		var v vector
		for column, into := range []any{&v.Title, &v.Mnemonics, &v.Secret} {
			if err := json.Unmarshal(row[column], into); err != nil {
				return nil, fmt.Errorf("row %d column %d: %w", i, column, err)
			}
		}
		vectors = append(vectors, v)
	}
	return vectors, nil
})

func readVectors(t *testing.T) []vector {
	t.Helper()
	vectors, err := loadVectors()
	if err != nil {
		t.Fatal(err)
	}
	return vectors
}

func combineMnemonics(mnemonics []string, passphrase string) ([]byte, error) {
	shares := make([]slip39.Share, 0, len(mnemonics))
	for _, mnemonic := range mnemonics {
		share, err := slip39.ParseShare(strings.Fields(mnemonic))
		if err != nil {
			return nil, err
		}
		shares = append(shares, share)
	}
	return slip39.Combine(shares, []byte(passphrase))
}

func TestVectors_FileHas45Cases(t *testing.T) {
	t.Parallel()
	if got := len(readVectors(t)); got != 45 {
		t.Fatalf("testdata/vectors.json has %d cases, want 45", got)
	}
}

func TestCombine_PassesTheOfficialVectors(t *testing.T) {
	t.Parallel()
	expectedErrors := map[int]error{
		2:  slip39.ErrChecksum,
		3:  slip39.ErrPadding,
		5:  slip39.ErrNotEnoughShares,
		6:  slip39.ErrMixedSets,
		7:  slip39.ErrMixedSets,
		8:  slip39.ErrMixedSets,
		9:  slip39.ErrMixedSets,
		13: slip39.ErrDigest,
		21: slip39.ErrChecksum,
		22: slip39.ErrPadding,
		24: slip39.ErrNotEnoughShares,
		25: slip39.ErrMixedSets,
		26: slip39.ErrMixedSets,
		32: slip39.ErrDigest,
		39: slip39.ErrWordCount,
	}
	for i, v := range readVectors(t) {
		t.Run(v.Title, func(t *testing.T) {
			t.Parallel()
			secret, err := combineMnemonics(v.Mnemonics, vectorPassphrase)
			if want, ok := expectedErrors[i+1]; ok && !errors.Is(err, want) {
				t.Errorf("error = %v, want %v", err, want)
			}
			if v.Secret == "" {
				if err == nil {
					t.Fatalf("the mnemonics restore %x, want an error", secret)
				}
				return
			}
			if err != nil {
				t.Fatalf("combine error = %v", err)
			}
			if got := hex.EncodeToString(secret); got != v.Secret {
				t.Errorf("secret = %s, want %s", got, v.Secret)
			}
		})
	}
}

func TestParseShare_ReadsTheFieldsOfAnExtendableVector(t *testing.T) {
	t.Parallel()
	v := readVectors(t)[41]
	share, err := slip39.ParseShare(strings.Fields(v.Mnemonics[0]))
	if err != nil {
		t.Fatal(err)
	}
	if !share.Extendable {
		t.Error("Extendable = false, want true")
	}
	if share.GroupThreshold != 1 || share.GroupCount != 1 || share.MemberThreshold != 1 {
		t.Errorf("thresholds = group %d of %d, member %d; want 1 of 1 and 1", share.GroupThreshold, share.GroupCount, share.MemberThreshold)
	}
	if len(share.Value) != 16 {
		t.Errorf("value has %d bytes, want 16", len(share.Value))
	}
}

func TestParseShare_ReadsTheFieldsOfAThresholdVector(t *testing.T) {
	t.Parallel()
	v := readVectors(t)[16]
	for _, mnemonic := range v.Mnemonics {
		share, err := slip39.ParseShare(strings.Fields(mnemonic))
		if err != nil {
			t.Fatal(err)
		}
		if share.GroupCount < 2 || share.GroupThreshold < 2 {
			t.Errorf("group threshold %d of %d, want a real group set", share.GroupThreshold, share.GroupCount)
		}
		if share.Identifier >= 1<<15 {
			t.Errorf("identifier %d does not fit 15 bits", share.Identifier)
		}
	}
}
