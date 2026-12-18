// Package address_codec preserves the original address codec API.
//
// Deprecated: Use github.com/Bithomp/xrpl-go-api/codec/addresscodec.
// The address_codec package remains available throughout v0.x and will be
// removed in v1.0.0.
package address_codec

import (
	"slices"

	"github.com/Bithomp/xrpl-go-api/codec/addresscodec"
	"github.com/Bithomp/xrpl-go-api/codec/xaddress"
	"github.com/Bithomp/xrpl-go-api/crypto"
)

const (
	mainPrefix = xaddress.MainPrefix
	testPrefix = xaddress.TestPrefix

	AccountAddressLength   = addresscodec.AccountAddressLength
	AccountPublicKeyLength = addresscodec.AccountPublicKeyLength
	FamilySeedLength       = addresscodec.FamilySeedLength
	NodePublicKeyLength    = addresscodec.NodePublicKeyLength
	PrivateKeyLength       = addresscodec.PrivateKeyLength

	AccountAddressPrefix   = addresscodec.AccountAddressPrefix
	NodePrivateKeyPrefix   = addresscodec.NodePrivateKeyPrefix
	FamilySeedPrefix       = addresscodec.FamilySeedPrefix
	AccountSecretKeyPrefix = addresscodec.AccountSecretKeyPrefix
	AccountPublicKeyPrefix = addresscodec.AccountPublicKeyPrefix
	NodePublicKeyPrefix    = addresscodec.NodePublicKeyPrefix

	ACCOUNT_ID         = AccountAddressPrefix
	ACCOUNT_PUBLIC_KEY = AccountPublicKeyPrefix
	NODE_PUBLIC        = NodePublicKeyPrefix
)

var (
	X_ADDRESS_PREFIX_BYTES_MAIN = []byte(mainPrefix)
	X_ADDRESS_PREFIX_BYTES_TEST = []byte(testPrefix)

	ErrInvalidAccountID     = addresscodec.ErrInvalidAccountID
	ErrInvalidNodePublicKey = addresscodec.ErrInvalidNodePublicKey
)

// Only callers that changed the legacy prefixes need a second Base58 pass.
func legacyPrefix(address string, test bool) string {
	prefix, standard := X_ADDRESS_PREFIX_BYTES_MAIN, mainPrefix
	if test {
		prefix, standard = X_ADDRESS_PREFIX_BYTES_TEST, testPrefix
	}
	if address == "" || string(prefix) == standard {
		return address
	}
	payload, err := crypto.Base58Decode(address, crypto.ALPHABET)
	if err != nil || len(payload) < len(standard) {
		return ""
	}
	return crypto.Base58Encode(slices.Concat(prefix, payload[len(standard):]), crypto.ALPHABET)
}

func ClassicAddressToXAddress(address string, tag *uint32, test bool) string {
	return legacyPrefix(addresscodec.ClassicAddressToXAddress(address, tag, test), test)
}

func XAddressToClassicAddress(address string) (string, *uint32, bool) {
	main, test := string(X_ADDRESS_PREFIX_BYTES_MAIN), string(X_ADDRESS_PREFIX_BYTES_TEST)
	if main != mainPrefix || test != testPrefix {
		payload, err := crypto.Base58Decode(address, crypto.ALPHABET)
		if err != nil || len(payload) < len(mainPrefix) {
			return "", nil, false
		}
		switch string(payload[:len(mainPrefix)]) {
		case main:
			copy(payload, mainPrefix)
		case test:
			copy(payload, testPrefix)
		default:
			return "", nil, false
		}
		address = crypto.Base58Encode(payload, crypto.ALPHABET)
	}
	return addresscodec.XAddressToClassicAddress(address)
}

func NodePublicToClassicAddress(nodePublic string) (string, error) {
	return addresscodec.NodePublicToClassicAddress(nodePublic)
}

func NodePublicToXAddress(nodePublic string, tag *uint32, test bool) string {
	return legacyPrefix(addresscodec.NodePublicToXAddress(nodePublic, tag, test), test)
}

func EncodeAccountID(accountID []byte) string {
	return addresscodec.EncodeAccountID(accountID)
}

func DecodeAccountID(address string) ([]byte, error) {
	return addresscodec.DecodeAccountID(address)
}

func DecodeNodePublic(nodePublic string) ([]byte, error) {
	return addresscodec.DecodeNodePublic(nodePublic)
}

func EncodeXAddress(accountID []byte, tag *uint32, test bool) string {
	return legacyPrefix(addresscodec.EncodeXAddress(accountID, tag, test), test)
}
