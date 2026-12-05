package syncformat_test

import (
	"bytes"
	"encoding/hex"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/syncformat"
)

// The expected bytes are frozen: another form fails to open what is stored and sent today.

func fixedRandom() *bytes.Reader { return bytes.NewReader(bytes.Repeat([]byte{0x07}, 64)) }

func fixedKeys() (key, older [32]byte) {
	for i := range key {
		key[i] = byte(i + 1)
		older[i] = byte(i + 101)
	}
	return key, older
}

func fixedMeta() note.Meta {
	return note.Meta{Path: "Life/Food/Soup.md", Size: 1234, MTime: 1_800_000_000, Hash: "abc123", Key: bytes.Repeat([]byte{0x33}, 32), Kind: note.KindMarkdown}
}

func fixedReader() share.Reader {
	return share.Reader{
		Root: bytes.Repeat([]byte{1}, 32), Box: bytes.Repeat([]byte{2}, 32), Label: "Anna", Fingerprint: "0F3A-11C2",
		AddedAt: time.Date(2026, time.December, 3, 9, 0, 0, 0, time.UTC),
	}
}

func checkBytes(t *testing.T, got []byte, err error, want string) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	if hex.EncodeToString(got) != want {
		t.Errorf("bytes = %x, want %s", got, want)
	}
}

func TestFormat_MatchesTheFrozenBytes(t *testing.T) {
	t.Parallel()
	format := syncformat.New()
	key, older := fixedKeys()
	vaultID, fileID := bytes.Repeat([]byte{0x11}, 16), bytes.Repeat([]byte{0x22}, 16)
	keys := share.Keys{{Epoch: 0, Key: key[:]}, {Epoch: 1, Key: older[:]}}
	reader := fixedReader()
	position := share.OwnerPosition{
		VaultID: vaultID, Version: 4, HeadID: [32]byte{9}, Epoch: 1, Folder: "Life/Food", Keys: keys, Readers: []share.Reader{reader}, KeyAccountEpoch: 2,
	}
	_, payload, err := identity.NewLinkDisplayer(bytes.NewReader(bytes.Repeat([]byte{0x05}, 256)), [16]byte{1, 2, 3}, "https://sync.example.org")
	if err != nil {
		t.Fatal(err)
	}

	t.Run("vault meta", func(t *testing.T) {
		got, err := format.SealVaultMeta(fixedRandom(), key, vaultID, fileID, fixedMeta())
		checkBytes(t, got, err,
			"010707070707070707070707070707070707070707070707071c28dacc9b21b4de1801267237976f4958c9f5449346a5f975"+
				"d91dc34b7f0e7cc12dc1ff3f0c6271c03dafb7fcbcca5216527cac7939d2cb4e7c65622515fdca3eb667d941a1181120dbdf"+
				"0f71decac1161c93348df0b225626884bbca667a1816af661b88de23636c366e647594a79b8ef6019b3dea0dee9eefddcc59"+
				"e90c47368fd2e7a08cb66f89c930c091889b535fe7b312171e1c77dbca7371c7d17c0d27e029bf610fb979fe581745e67157"+
				"379c3dfed1819f5897b30cbd9becc6b4f8de3009a616ddb00c93b7ead88c6139be")
	})
	t.Run("share meta", func(t *testing.T) {
		got, err := format.SealShareMeta(fixedRandom(), key, vaultID, fileID, 2, fixedMeta())
		checkBytes(t, got, err,
			"010707070707070707070707070707070707070707070707071c28dacc9b21b4de1801267237976f4958c9f5449346a5f975"+
				"d91dc34b7f0e7cc12dc1ff3f0c6271c03dafb7fcbcca5216527cac7939d2cb4e7c65622515fdca3eb667d941a1181120dbdf"+
				"0f71decac1161c93348df0b225626884bbca667a1816af661b88de23636c366e647594a79b8ef6019b3dea0dee9eefddcc59"+
				"e90c47368fd2e7a08cb66f89c930c091889b535fe7b312171e1c77dbca7371c7d17c0d27e029bf610fb979fe581745e67157"+
				"379c3dfed1819f5897b30cbd9becc6b4f8fbdcd2e1022b3ebca70519cc8d37c2db")
	})
	t.Run("share body", func(t *testing.T) {
		got, err := format.SealBody(fixedRandom(), key, vaultID, 2, share.Body{Name: "Food"})
		checkBytes(t, got, err, "010707070707070707070707070707070707070707070707071c28c4cc822cb4de180b207b369a548acc3ad29c42174af4efb1074f01d770")
	})
	t.Run("previous key", func(t *testing.T) {
		got, err := format.SealPreviousKey(fixedRandom(), key, older, vaultID, 3)
		checkBytes(t, got, err, "01070707070707070707070707070707070707070707070707026ccdc58623fd885723206423ca5a5242dbad6f8549aeab65c3406fe88ee4821f128e03f081cfbd7f1ec3f1d8d03daf")
	})
	t.Run("link message", func(t *testing.T) {
		got := format.EncodeLinkMessage(share.LinkMessage{Kind: share.MessageJoin, Chain: []byte{1, 2, 3}, Name: "Mac", Invitation: "inv"})
		checkBytes(t, got, nil, "7b226b223a226a6f696e222c2263223a2241514944222c226e223a224d6163222c2269223a22696e76227d")
	})
	t.Run("keys", func(t *testing.T) {
		got, err := format.EncodeKeys(keys)
		checkBytes(t, got, err,
			"5b7b2265706f6368223a302c226b6579223a2241514944424155474277674a4367734d445134504542455345785156466863"+
				"5947526f62484230654879413d227d2c7b2265706f6368223a312c226b6579223a225a575a6e61476c7161327874626d3977"+
				"63584a7a6448563264336835656e74386658352f674947436734513d227d5d")
	})
	t.Run("owner body", func(t *testing.T) {
		body := share.OwnerBody{Folder: "Life/Food", Key: key[:], Reader: &reader, AccountEpoch: 2, At: reader.AddedAt}
		got, err := format.EncodeOwnerBody(body)
		checkBytes(t, got, err,
			"7b22666f6c646572223a224c6966652f466f6f64222c226b6579223a2241514944424155474277674a4367734d4451345045"+
				"424553457851564668635947526f62484230654879413d222c22726561646572223a7b22726f6f74223a2241514542415145"+
				"4241514542415145424151454241514542415145424151454241514542415145424151453d222c22626f78223a2241674943"+
				"4167494341674943416749434167494341674943416749434167494341674943416749434167493d222c226c6162656c223a"+
				"22416e6e61222c2266696e6765727072696e74223a22304633412d31314332222c2261646465644174223a22323032362d31"+
				"322d30335430393a30303a30305a227d2c226163636f756e7445706f6368223a322c226174223a22323032362d31322d3033"+
				"5430393a30303a30305a227d")
	})
	t.Run("sealed owner position", func(t *testing.T) {
		got, err := format.SealOwnerPosition(fixedRandom(), key, vaultID, position)
		checkBytes(t, got, err,
			"010707070707070707070707070707070707070707070707071c28dccc9a25e2ad5e6f753617ea6c7472ff9f45b96190855d"+
				"ef7abd2c5e2254e15ec6f32f13742b8722a8b7feb7ca5213466ef42c6886b21a6e731b7458be8e2ca0759413ee190f23d5c3"+
				"012a9783cf1c12ee62f0a6cf731f3ef9edb730074e6bf91b4df5885e351160133208c2dacdf3a07ccd40bc70b8e3b9a0eb38"+
				"f64b1b7b87d3abfe9fa06f82c72ecf9095ce075fd6fa5452117a38948e717dc59a395474e233c43a0dfc29b11b5f47fc615b"+
				"35d778a7d39b9d39e6da68dffa99a1d6af1ef7dcd8b6afd54f3b52a00caacbe4332876989ea2ac395f87c6ebda36b5e49f47"+
				"d743518461532bc68647b0c7cf7c0b9a1620c98f75e7f538ffc2ccc1f1b307953e91bfbdff2a7340772708b568cc2162515a"+
				"652a4f24a58eb4c5429c39e4ff808062166cc7dbfa17d33eefdc3bc5e93688516b79cf5d8aa7f2476a234661c160fe3f78b3"+
				"2b69213c0600f43e4327a9815e739b2fb3ea5553d7a56c51c9e30a9a6f06500c9a26b102e3052320eab13f53b92159e36057"+
				"bd18e8de4619a964ccbcf3aa33101ac51d82971a59b450c7c21275a0affed04e9c377bd2f73c2f101bf2a92e5a6c217dff53"+
				"35d04d3171cc67f2a9c706e0ec2898781c78217d4c8006951f3a17074d207b4199213fd02909aa751e9e8943cf6942151e03"+
				"6556db3db94ec72cb4c7a950cebf9328302d7e1e7ef0a765e9047b456207f6ca1a5916dcacb51afecffcc788e8b08cd5a989"+
				"a35d3b26b5d3efafee52d4b310d198bbafe8")
	})
	t.Run("link", func(t *testing.T) {
		got, err := format.NewLink(share.LinkInvitation{Payload: payload, Folder: "Food", Fingerprint: "0F3A 9C21", ExpiresAt: time.Unix(1_800_000_000, 0).UTC()})
		if err != nil || got !=
			"numen-share:eyJ2IjoxLCJwIjoibnVtZW46Ly9saW5rP3Y9MVx1MDAyNmM9QVFJREFBQUFBQUFBQUFBQUFBQUFBQVx1MDAyNms9"+
				"VUtZVUNiSGQwREplbXhhM0FPY1o2WGNzQndBTEc5ZDRicEI4WlQwZ1NWMFx1MDAyNnM9QlFVRkJRVUZCUVVGQlFVRkJRVUZCUVx1"+
				"MDAyNmg9aHR0cHMlM0ElMkYlMkZzeW5jLmV4YW1wbGUub3JnIiwiZiI6IkZvb2QiLCJpIjoiMEYzQSA5QzIxIiwiZSI6MTgwMDAw"+
				"MDAwMH0VDY-A" {
			t.Errorf("link = %q, %v", got, err)
		}
	})
}
