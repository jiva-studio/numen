package syncformat_test

import (
	"reflect"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
)

func TestCatalogBody_EncodesAsJSONAndReadsItBack(t *testing.T) {
	for name, tc := range map[string]struct {
		body vaultlink.CatalogBody
		want string
	}{
		"a body that lists keys of two epochs": {
			body: vaultlink.CatalogBody{
				LocalID: "loc", Name: "Vault", Key: []byte{1},
				Keys:    []vaultlink.VaultKey{{Epoch: 0, Key: []byte{1}}, {Epoch: 2, Key: []byte{3}}},
				Removed: true,
			},
			want: `{"localId":"loc","name":"Vault","key":"AQ==","keys":[{"epoch":0,"key":"AQ=="},{"epoch":2,"key":"Aw=="}],"removed":true}`,
		},
		"a body of the first epoch that lists no keys": {
			body: vaultlink.CatalogBody{LocalID: "loc", Name: "Vault", Key: []byte{1}},
			want: `{"localId":"loc","name":"Vault","key":"AQ==","keys":null}`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			raw, err := tc.body.Encode()
			if err != nil || string(raw) != tc.want {
				t.Errorf("Encode = %s, %v, want %s", raw, err, tc.want)
			}

			got, err := vaultlink.ParseCatalogBody([]byte(tc.want))

			if err != nil || !reflect.DeepEqual(got, tc.body) {
				t.Errorf("ParseCatalogBody = %+v, %v, want %+v", got, err, tc.body)
			}
		})
	}
}

func TestCatalogBody_ReturnsAnErrorForTextThatIsNotJSON(t *testing.T) {
	if _, err := vaultlink.ParseCatalogBody([]byte("{")); err == nil {
		t.Error("ParseCatalogBody({) = nil error, want an error")
	}
}
