// Package xaddress encodes and decodes X-addresses using raw account IDs.
package xaddress

import (
	"encoding/binary"
	"errors"

	"github.com/Bithomp/xrpl-go-api/crypto"
)

const (
	// AccountIDLength is the size of the account ID in bytes.
	AccountIDLength = 20

	// MainPrefix and TestPrefix identify the network in the binary payload.
	MainPrefix = "\x05\x44"
	TestPrefix = "\x04\x93"

	prefixSize  = len(MainPrefix)
	flagOffset  = prefixSize + AccountIDLength
	suffixSize  = 1 + 4 + 4 // Tag flag, little-endian tag and reserved bytes.
	payloadSize = flagOffset + suffixSize
)

// ErrInvalidAddress indicates a payload with an invalid size or network prefix.
var ErrInvalidAddress = errors.New("invalid X-address")

// Encode encodes a 20-byte account ID for the main or test network.
// A nil tag omits the destination tag. A pointer to zero encodes tag zero.
func Encode(accountID []byte, tag *uint32, test bool) string {
	prefix := MainPrefix
	if test {
		prefix = TestPrefix
	}
	payload := make([]byte, 0, payloadSize+4) // Leave room for the Base58 checksum.
	payload = append(payload, prefix...)
	payload = append(payload, accountID...)
	var suffix [suffixSize]byte
	if tag != nil {
		suffix[0] = 1
		binary.LittleEndian.PutUint32(suffix[1:], *tag)
	}
	payload = append(payload, suffix[:]...)
	return crypto.Base58Encode(payload, crypto.ALPHABET)
}

// Decode returns the account ID, optional destination tag and test network flag.
// A nil tag denotes an address without a destination tag.
func Decode(address string) ([]byte, *uint32, bool, error) {
	payload, err := crypto.Base58Decode(address, crypto.ALPHABET)
	if err != nil {
		return nil, nil, false, err
	}
	if len(payload) != payloadSize {
		return nil, nil, false, ErrInvalidAddress
	}
	var test bool
	switch string(payload[:prefixSize]) {
	case MainPrefix:
	case TestPrefix:
		test = true
	default:
		return nil, nil, false, ErrInvalidAddress
	}
	var tag *uint32
	if payload[flagOffset] == 1 {
		tag = new(binary.LittleEndian.Uint32(payload[flagOffset+1:]))
	}
	return payload[prefixSize:flagOffset], tag, test, nil
}
