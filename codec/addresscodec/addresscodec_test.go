package addresscodec

import (
	"testing"
)

func TestNodePublicToClassicAddress(t *testing.T) {
	table := []struct {
		nodePublic string
		rAddress   string
	}{
		{"nHBtDzdRDykxiuv7uSMPTcGexNm879RUUz5GW4h1qgjbtyvWZ1LE", "rHiJahydBswnAUMZk5yhTjTvcjBE1fXAGh"},
	}

	for _, table := range table {
		result, err := NodePublicToClassicAddress(table.nodePublic)
		if err != nil {
			t.Errorf("NodePublicToClassicAddress was incorrect, got: %v, want: %v.", err, nil)
		}

		if result != table.rAddress {
			t.Errorf("NodePublicToClassicAddress was incorrect, got: %s, want: %s.", result, table.rAddress)
		}
	}
}

func TestDecodeAccountID(t *testing.T) {
	table := []struct {
		rAddress  string
		accountID []byte
	}{
		{"rsuUjfWxrACCAwGQDsNeZUhpzXf1n1NK5Z", []byte{0x1f, 0xcf, 0xab, 0x86, 0x1b, 0xb2, 0x98, 0x3f, 0x7c, 0x7d, 0xca, 0x75, 0x1b, 0xff, 0xd2, 0x89, 0x76, 0x52, 0x89, 0x09}},
		{"rsEUPfWoWZNikoqr9ZZg7vPpNgPG9XXB43", []byte{0x18, 0x9f, 0x93, 0x5b, 0xc2, 0x61, 0xb3, 0xbc, 0x83, 0x25, 0x3b, 0xe0, 0x4a, 0x2f, 0xca, 0x81, 0x1b, 0xa2, 0xc4, 0x80}},
	}

	for _, table := range table {
		result, err := DecodeAccountID(table.rAddress)
		if err != nil {
			t.Errorf("DecodeAccountID was incorrect, got: %v, want: %v.", err, nil)
		}

		if len(result) != len(table.accountID) {
			t.Errorf("DecodeAccountID was incorrect, got: %d, want: %d.", len(result), len(table.accountID))
		}

		for i := 0; i < len(result); i++ {
			if result[i] != table.accountID[i] {
				t.Errorf("DecodeAccountID was incorrect for byte %d, got: %d, want: %d.", i, result[i], table.accountID[i])
				break
			}
		}
	}
}
