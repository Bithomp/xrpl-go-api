package addresscodec

import (
	"testing"
)

func TestClassicAddressToXAddress(t *testing.T) {
	table := []struct {
		rAddress string
		tag      *uint32
		test     bool
		xAddress string
	}{
		{"rsuUjfWxrACCAwGQDsNeZUhpzXf1n1NK5Z", nil, false, "X7czuu79XJ4GHhN5bsHDNyNjCrDFgjXw9rE9ELS86d47DXo"},
		{"rHiJahydBswnAUMZk5yhTjTvcjBE1fXAGh", nil, false, "XVQT4qc3xZCA2agKHNTvqRNMKknq8BDqhRnEX6o9mV1GPC5"},
		{"rsEUPfWoWZNikoqr9ZZg7vPpNgPG9XXB43", new(uint32(123)), false, "X721hAAhjjN1AksX7aZLLtFG6Ks4zy63VEmzcFBdNmTdWUa"},
		{"rsEUPfWoWZNikoqr9ZZg7vPpNgPG9XXB43", new(uint32(0)), false, "X721hAAhjjN1AksX7aZLLtFG6Ks4zyeo1pUFGC3HrjJL2p4"},
		{"rsEUPfWoWZNikoqr9ZZg7vPpNgPG9XXB43", new(uint32(123)), true, "T7WPVhasbg8uPEF3juJfNt2Bwk2BWZMwSRjSvVR9qMW7kdu"},
	}

	for _, table := range table {
		result := ClassicAddressToXAddress(table.rAddress, table.tag, table.test)
		if result != table.xAddress {
			t.Errorf("ClassicAddressToXAddress was incorrect, got: %s, want: %s.", result, table.xAddress)
		}
	}
}

func TestXAddressToClassicAddress(t *testing.T) {
	table := []struct {
		xAddress string
		rAddress string
		tag      *uint32
		test     bool
	}{
		{"X7czuu79XJ4GHhN5bsHDNyNjCrDFgjXw9rE9ELS86d47DXo", "rsuUjfWxrACCAwGQDsNeZUhpzXf1n1NK5Z", nil, false},
		{"X721hAAhjjN1AksX7aZLLtFG6Ks4zy63VEmzcFBdNmTdWUa", "rsEUPfWoWZNikoqr9ZZg7vPpNgPG9XXB43", new(uint32(123)), false},
		{"X721hAAhjjN1AksX7aZLLtFG6Ks4zyeo1pUFGC3HrjJL2p4", "rsEUPfWoWZNikoqr9ZZg7vPpNgPG9XXB43", new(uint32(0)), false},
		{"T7WPVhasbg8uPEF3juJfNt2Bwk2BWZMwSRjSvVR9qMW7kdu", "rsEUPfWoWZNikoqr9ZZg7vPpNgPG9XXB43", new(uint32(123)), true},
	}

	for _, table := range table {
		result, tag, test := XAddressToClassicAddress(table.xAddress)
		if result != table.rAddress {
			t.Errorf("XAddressToClassicAddress was incorrect, got: %s, want: %s.", result, table.rAddress)
		}

		if tag == nil || table.tag == nil {
			if tag != table.tag {
				t.Errorf("XAddressToClassicAddress was incorrect, got: %d, want: %d.", tag, table.tag)
			}
		} else if *tag != *(table.tag) {
			t.Errorf("XAddressToClassicAddress was incorrect, got: %d, want: %d.", *tag, *table.tag)
		}

		if test != table.test {
			t.Errorf("XAddressToClassicAddress was incorrect, got: %t, want: %t.", test, table.test)
		}
	}
}

func TestNodePublicToXAddress(t *testing.T) {
	table := []struct {
		nodePublic string
		xAddress   string
		tag        *uint32
		test       bool
	}{
		{"nHBtDzdRDykxiuv7uSMPTcGexNm879RUUz5GW4h1qgjbtyvWZ1LE", "XVQT4qc3xZCA2agKHNTvqRNMKknq8BDqhRnEX6o9mV1GPC5", nil, false},
		{"nHBtDzdRDykxiuv7uSMPTcGexNm879RUUz5GW4h1qgjbtyvWZ1LE", "TVKy8AmfFXDyrcSvZsU6jQzEoBceHk11rbp6qPpg4sxWHCg", nil, true},
	}

	for _, table := range table {
		result := NodePublicToXAddress(table.nodePublic, table.tag, table.test)
		if result != table.xAddress {
			t.Errorf("NodePublicToXAddress was incorrect, got: %s, want: %s.", result, table.xAddress)
		}
	}
}
