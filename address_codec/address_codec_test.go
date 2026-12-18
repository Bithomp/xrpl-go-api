package address_codec_test

import (
	"testing"

	"github.com/Bithomp/xrpl-go-api/address_codec"
	"github.com/Bithomp/xrpl-go-api/codec/addresscodec"
)

const classic = "rsEUPfWoWZNikoqr9ZZg7vPpNgPG9XXB43"

func TestCompatibility(t *testing.T) {
	id, err := address_codec.DecodeAccountID(classic)
	if err != nil || address_codec.EncodeAccountID(id) != classic {
		t.Fatalf("classic address round trip failed: %v", err)
	}
	for _, test := range []bool{false, true} {
		for _, tag := range []*uint32{nil, new(uint32(0)), new(^uint32(0))} {
			want := addresscodec.ClassicAddressToXAddress(classic, tag, test)
			got := address_codec.ClassicAddressToXAddress(classic, tag, test)
			if got != want || address_codec.EncodeXAddress(id, tag, test) != want {
				t.Fatalf("legacy X-address %q, want %q", got, want)
			}
			address, decoded, network := address_codec.XAddressToClassicAddress(got)
			if address != classic || network != test || (decoded == nil) != (tag == nil) || tag != nil && *decoded != *tag {
				t.Fatalf("legacy round trip failed for %q", got)
			}
		}
	}
	if _, err := address_codec.DecodeAccountID(addresscodec.EncodeAccountID(nil)); err != address_codec.ErrInvalidAccountID {
		t.Fatalf("unexpected account ID error: %v", err)
	}
	if _, err := address_codec.DecodeNodePublic(classic); err != address_codec.ErrInvalidNodePublicKey {
		t.Fatalf("unexpected node public key error: %v", err)
	}
}

func TestLegacyPrefixesAreIsolated(t *testing.T) {
	original := address_codec.X_ADDRESS_PREFIX_BYTES_MAIN
	t.Cleanup(func() { address_codec.X_ADDRESS_PREFIX_BYTES_MAIN = original })
	standard := addresscodec.ClassicAddressToXAddress(classic, nil, false)
	address_codec.X_ADDRESS_PREFIX_BYTES_MAIN = []byte{0x05, 0x45}
	custom := address_codec.ClassicAddressToXAddress(classic, nil, false)
	if custom == standard || addresscodec.ClassicAddressToXAddress(classic, nil, false) != standard {
		t.Fatal("custom prefix should affect only the legacy codec")
	}
	if got, _, test := address_codec.XAddressToClassicAddress(custom); got != classic || test {
		t.Fatal("legacy codec failed to decode custom prefix")
	}
}
