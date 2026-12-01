package models

import (
	"encoding/json"
	"testing"
)

func TestNetworkIDs(t *testing.T) {
	for _, tc := range []struct {
		name    string
		network NetworkID
		id      NetworkID
		isXahau bool
	}{
		{name: "XRPL Mainnet", network: NetworkXRPLMainnet, id: 0},
		{name: "XRPL Testnet", network: NetworkXRPLTestnet, id: 1},
		{name: "XRPL Devnet", network: NetworkXRPLDevnet, id: 2},
		{name: "XRPL AMM Devnet", network: NetworkXRPLAMMDevnet, id: 25},
		{name: "Xahau Mainnet", network: NetworkXahauMainnet, id: 21337, isXahau: true},
		{name: "Xahau Testnet", network: NetworkXahauTestnet, id: 21338, isXahau: true},
		{name: "Xahau JSHooks Testnet", network: NetworkXahauJSHooks, id: 31338, isXahau: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.network != tc.id {
				t.Errorf("network ID = %d, want %d", tc.network, tc.id)
			}
			if got := tc.network.IsXahau(); got != tc.isXahau {
				t.Errorf("IsXahau() = %t, want %t", got, tc.isXahau)
			}
		})
	}
}

func TestNetworkIDJSONRange(t *testing.T) {
	var id NetworkID
	if err := json.Unmarshal([]byte(`65535`), &id); err != nil || id != 65535 {
		t.Fatalf("expected maximum uint16 network ID, got %d with error %v", id, err)
	}
	if err := json.Unmarshal([]byte(`65536`), &id); err == nil {
		t.Fatal("expected JSON decoding to reject a network ID above the uint16 range")
	}
}
