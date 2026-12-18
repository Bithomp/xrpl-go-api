// Package addresscodec converts between account IDs, classic addresses,
// X-addresses and node public keys.
package addresscodec

import (
	"errors"

	"github.com/Bithomp/xrpl-go-api/crypto"
)

const (
	AccountAddressLength   = 20
	AccountPublicKeyLength = 33
	FamilySeedLength       = 16
	NodePublicKeyLength    = 33
	PrivateKeyLength       = 32
)

const (
	AccountAddressPrefix   = 0x00
	NodePrivateKeyPrefix   = 0x20
	FamilySeedPrefix       = 0x21
	AccountSecretKeyPrefix = 0x22
	AccountPublicKeyPrefix = 0x23
	NodePublicKeyPrefix    = 0x1C
)

var (
	ErrInvalidAccountID     = errors.New("invalid account id")
	ErrInvalidNodePublicKey = errors.New("invalid node public key")
)

// NodePublicToClassicAddress derives a classic address from a node public key.
func NodePublicToClassicAddress(nodePublic string) (string, error) {
	key, err := DecodeNodePublic(nodePublic)
	if err != nil {
		return "", err
	}
	return EncodeAccountID(crypto.Sha256RipeMD160(key)), nil
}

// EncodeAccountID encodes a 20-byte account ID as a classic address.
func EncodeAccountID(accountID []byte) string {
	return crypto.Base58Encode(append([]byte{AccountAddressPrefix}, accountID...), crypto.ALPHABET)
}

// DecodeAccountID decodes a classic address into its 20-byte account ID.
func DecodeAccountID(address string) ([]byte, error) {
	decoded, err := crypto.Base58Decode(address, crypto.ALPHABET)
	if err != nil {
		return nil, err
	}
	if len(decoded) != 1+AccountAddressLength {
		return nil, ErrInvalidAccountID
	}
	return decoded[1:], nil
}

// DecodeNodePublic decodes a Base58-encoded node public key.
func DecodeNodePublic(nodePublic string) ([]byte, error) {
	decoded, err := crypto.Base58Decode(nodePublic, crypto.ALPHABET)
	if err != nil {
		return nil, err
	}
	if len(decoded) != 1+NodePublicKeyLength || decoded[0] != NodePublicKeyPrefix {
		return nil, ErrInvalidNodePublicKey
	}
	return decoded[1:], nil
}
