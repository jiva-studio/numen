package syncformat_test

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/syncformat"
)

func newInvitation(t *testing.T, server string) share.LinkInvitation {
	t.Helper()
	_, payload, err := identity.NewLinkDisplayer(rand.Reader, [16]byte{1, 2, 3}, server)
	if err != nil {
		t.Fatal(err)
	}
	return share.LinkInvitation{Payload: payload, Folder: "Food", Fingerprint: "0F3A 9C21", ExpiresAt: time.Unix(1_800_000_000, 0).UTC()}
}

func TestParseLink_ReadsWhatNewLinkWrote(t *testing.T) {
	want := newInvitation(t, "https://sync.example.org")

	text, err := syncformat.New().NewLink(want)
	if err != nil {
		t.Fatal(err)
	}
	got, err := syncformat.New().ParseLink(text)

	if err != nil || got != want {
		t.Errorf("link = %+v, %v, want %+v", got, err, want)
	}
}

func TestParseLink_RefusesWhatIsNotAnIntactLinkWithAServer(t *testing.T) {
	text, err := syncformat.New().NewLink(newInvitation(t, "https://sync.example.org"))
	if err != nil {
		t.Fatal(err)
	}
	noServer, err := syncformat.New().NewLink(newInvitation(t, ""))
	if err != nil {
		t.Fatal(err)
	}
	flip := "A"
	if text[20] == 'A' {
		flip = "B"
	}
	for name, bad := range map[string]string{
		"empty": "", "another scheme": "numen-link:" + strings.TrimPrefix(text, "numen-share:"), "cut": text[:len(text)-3],
		"changed": text[:20] + flip + text[21:], "no server": noServer, "not base64": "numen-share:!!!",
	} {
		if _, err := syncformat.New().ParseLink(bad); !errors.Is(err, share.ErrBadLink) {
			t.Errorf("%s: error = %v, want ErrBadLink", name, err)
		}
	}
}

func encodeTestLink(body []byte) string {
	digest := sha256.Sum256(body)
	raw := append(append([]byte(nil), body...), digest[:4]...)
	return "numen-share:" + base64.RawURLEncoding.EncodeToString(raw)
}

func TestNewLink_WritesVersionOneAndFourByteDigest(t *testing.T) {
	inv := newInvitation(t, "https://sync.example.org")
	text, err := syncformat.New().NewLink(inv)
	if err != nil {
		t.Fatal(err)
	}
	encoded, ok := strings.CutPrefix(text, "numen-share:")
	if !ok {
		t.Fatalf("missing prefix in %q", text)
	}
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}
	body, check := raw[:len(raw)-4], raw[len(raw)-4:]
	digest := sha256.Sum256(body)
	if !bytes.Equal(check, digest[:4]) {
		t.Fatalf("check = %x, want %x", check, digest[:4])
	}
	var parsed struct {
		Version int `json:"v"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed.Version != 1 {
		t.Fatalf("version = %d, want 1", parsed.Version)
	}
}

func TestParseLink_EnforcesPrefixSizeDigestVersionAndEncoding(t *testing.T) {
	inv := newInvitation(t, "https://sync.example.org")
	validText, err := syncformat.New().NewLink(inv)
	if err != nil {
		t.Fatal(err)
	}
	encoded := strings.TrimPrefix(validText, "numen-share:")
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}
	body := raw[:len(raw)-4]

	t.Run("missing prefix on valid encoded payload", func(t *testing.T) {
		if _, err := syncformat.New().ParseLink(encoded); !errors.Is(err, share.ErrBadLink) {
			t.Fatalf("err = %v, want ErrBadLink", err)
		}
	})

	t.Run("exact max encoded length 2048 succeeds", func(t *testing.T) {
		padded := append(append([]byte(nil), body...), bytes.Repeat([]byte{' '}, 1532-len(body))...)
		atLimit := encodeTestLink(padded)
		if gotLen := len(strings.TrimPrefix(atLimit, "numen-share:")); gotLen != 2048 {
			t.Fatalf("encoded length = %d, want 2048", gotLen)
		}
		got, err := syncformat.New().ParseLink(atLimit)
		if err != nil || got != inv {
			t.Fatalf("ParseLink at limit = (%+v, %v), want (%+v, nil)", got, err, inv)
		}
	})

	t.Run("encoded length above 2048 is rejected", func(t *testing.T) {
		padded := append(append([]byte(nil), body...), bytes.Repeat([]byte{' '}, 1533-len(body))...)
		overLimit := encodeTestLink(padded)
		if _, err := syncformat.New().ParseLink(overLimit); !errors.Is(err, share.ErrBadLink) {
			t.Fatalf("err = %v, want ErrBadLink", err)
		}
	})

	t.Run("corrupt base64 trailing char after valid decoded bytes", func(t *testing.T) {
		pad := (3 - ((len(body) + 4) % 3)) % 3
		aligned := append(append([]byte(nil), body...), bytes.Repeat([]byte{' '}, pad)...)
		corrupt := encodeTestLink(aligned) + "!"
		if _, err := syncformat.New().ParseLink(corrupt); !errors.Is(err, share.ErrBadLink) {
			t.Fatalf("err = %v, want ErrBadLink", err)
		}
	})

	t.Run("raw shorter than check size", func(t *testing.T) {
		tooShort := "numen-share:" + base64.RawURLEncoding.EncodeToString([]byte{1, 2})
		if _, err := syncformat.New().ParseLink(tooShort); !errors.Is(err, share.ErrBadLink) {
			t.Fatalf("err = %v, want ErrBadLink", err)
		}
	})

	t.Run("corrupt digest byte with intact JSON body", func(t *testing.T) {
		badCheck := append([]byte(nil), raw...)
		badCheck[len(badCheck)-1] ^= 0xff
		link := "numen-share:" + base64.RawURLEncoding.EncodeToString(badCheck)
		if _, err := syncformat.New().ParseLink(link); !errors.Is(err, share.ErrBadLink) {
			t.Fatalf("err = %v, want ErrBadLink", err)
		}
	})

	t.Run("invalid JSON with valid digest", func(t *testing.T) {
		if _, err := syncformat.New().ParseLink(encodeTestLink([]byte("{not-json"))); !errors.Is(err, share.ErrBadLink) {
			t.Fatalf("err = %v, want ErrBadLink", err)
		}
	})

	t.Run("wrong version with valid digest and payload", func(t *testing.T) {
		wrongVer, err := json.Marshal(map[string]any{
			"v": 2,
			"p": inv.Payload.Text(),
			"f": inv.Folder,
			"i": inv.Fingerprint,
			"e": inv.ExpiresAt.Unix(),
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := syncformat.New().ParseLink(encodeTestLink(wrongVer)); !errors.Is(err, share.ErrBadLink) {
			t.Fatalf("err = %v, want ErrBadLink", err)
		}
	})
}
