package xaddress_test

import (
	"bytes"
	"testing"

	"github.com/Bithomp/xrpl-go-api/codec/xaddress"
	"github.com/Bithomp/xrpl-go-api/crypto"
)

func TestEncodeDecode(t *testing.T) {
	id := []byte{0x18, 0x9f, 0x93, 0x5b, 0xc2, 0x61, 0xb3, 0xbc, 0x83, 0x25, 0x3b, 0xe0, 0x4a, 0x2f, 0xca, 0x81, 0x1b, 0xa2, 0xc4, 0x80}
	for _, tc := range []struct {
		tag     *uint32
		test    bool
		address string
	}{
		{nil, false, "X721hAAhjjN1AksX7aZLLtFG6Ks4zyZyCjkUbh5LBFgz3La"},
		{new(uint32(123)), false, "X721hAAhjjN1AksX7aZLLtFG6Ks4zy63VEmzcFBdNmTdWUa"},
		{new(uint32(0)), false, "X721hAAhjjN1AksX7aZLLtFG6Ks4zyeo1pUFGC3HrjJL2p4"},
		{new(uint32(123)), true, "T7WPVhasbg8uPEF3juJfNt2Bwk2BWZMwSRjSvVR9qMW7kdu"},
	} {
		if got := xaddress.Encode(id, tc.tag, tc.test); got != tc.address {
			t.Errorf("Encode = %q, want %q", got, tc.address)
		}
		got, tag, test, err := xaddress.Decode(tc.address)
		if err != nil || !bytes.Equal(got, id) || test != tc.test {
			t.Errorf("Decode(%q) = %x, test=%t, err=%v", tc.address, got, test, err)
		}
		if (tag == nil) != (tc.tag == nil) || tag != nil && *tag != *tc.tag {
			t.Errorf("wrong tag for %q", tc.address)
		}
	}
}

func TestDecodeInvalid(t *testing.T) {
	for _, address := range []string{
		"",
		"X721hAAhjjN1AksX7aZLLtFG6Ks4zy63VEmzcFBdNmTdWU1",
		crypto.Base58Encode([]byte(xaddress.MainPrefix), crypto.ALPHABET),
		crypto.Base58Encode(make([]byte, 31), crypto.ALPHABET),
	} {
		if _, _, _, err := xaddress.Decode(address); err == nil {
			t.Errorf("Decode(%q) succeeded", address)
		}
	}
}
