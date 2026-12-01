package models

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestAccountGetSettings(t *testing.T) {
	for _, tc := range []struct {
		name    string
		account string
		options AccountSettingsOptions
		want    string
	}{
		{
			name:    "XRPL includes disabled flags",
			account: `{"Flags":8388608,"Domain":"746573742E626974686F6D702E636F6D"}`,
			want:    `{"defaultRipple":true,"allowTrustLineLocking":false,"domain":"test.bithomp.com"}`,
		},
		{
			name:    "XRPL Testnet interprets the high bits as trust line flags",
			account: `{"Flags":3254784000}`,
			options: AccountSettingsOptions{Network: NetworkXRPLTestnet},
			want:    `{"allowTrustLineClawback":true,"allowTrustLineLocking":true}`,
		},
		{
			name:    "Xahau Testnet interprets the high bits as hooks URI tokens and remit flags",
			account: `{"Flags":3254779904}`,
			options: AccountSettingsOptions{Network: NetworkXahauTestnet},
			want:    `{"tshCollect":true,"uriTokenIssuer":true,"disallowIncomingRemit":true}`,
		},
		{
			name:    "Xahau includes disabled flags and uses its own clawback bit",
			account: `{"Flags":1073745920,"EmailHash":"AC143BF8B62329B70917F5BA2347BC99","Domain":"7769657473652E636F6D","RegularKey":"r9PfV3sQpKLWxccdg3HL2FXKxGW2orAcLE","signer_lists":[]}`,
			options: AccountSettingsOptions{Network: NetworkXahauMainnet},
			want: `{
				"tshCollect":false,
				"uriTokenIssuer":true, "disallowIncomingRemit":false, "allowTrustLineClawback":true, "blackholed":false,
				"emailHash":"AC143BF8B62329B70917F5BA2347BC99", "domain":"wietse.com",
				"regularKey":"r9PfV3sQpKLWxccdg3HL2FXKxGW2orAcLE"
			}`,
		},
		{
			name:    "JSHooks Testnet uses Xahau flags",
			account: `{"Flags":3254784000}`,
			options: AccountSettingsOptions{Network: NetworkXahauJSHooks},
			want:    `{"tshCollect":true,"uriTokenIssuer":true,"disallowIncomingRemit":true,"allowTrustLineClawback":true}`,
		},
		{
			name:    "decodes fields and transfer rate",
			account: `{"MessageKey":"02ABCD","TransferRate":1004999999,"TickSize":0,"WalletLocator":"ABCD","NFTokenMinter":"rMinter","AccountTxnID":"DEADBEEF"}`,
			want:    `{"messageKey":"02ABCD","transferRate":1.004999999,"tickSize":0,"walletLocator":"ABCD","nftokenMinter":"rMinter","enableTransactionIDTracking":true,"allowTrustLineLocking":false}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var data AccountData
			if err := json.Unmarshal([]byte(tc.account), &data); err != nil {
				t.Fatal(err)
			}
			output, err := json.Marshal(data.GetSettings(tc.options))
			if err != nil {
				t.Fatal(err)
			}
			var got map[string]json.RawMessage
			if err := json.Unmarshal(output, &got); err != nil {
				t.Fatal(err)
			}
			want := make(map[string]json.RawMessage)
			for _, flag := range []string{
				"passwordSpent", "requireDestTag", "requireAuth", "depositAuth", "disallowXRP", "disableMaster",
				"noFreeze", "globalFreeze", "defaultRipple", "disallowIncomingNFTokenOffer", "disallowIncomingCheck",
				"disallowIncomingPayChan", "disallowIncomingTrustline", "allowTrustLineClawback", "enableTransactionIDTracking",
			} {
				want[flag] = json.RawMessage("false")
			}
			if err := json.Unmarshal([]byte(tc.want), &want); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				expected, _ := json.Marshal(want)
				t.Errorf("settings = %s, want %s", output, expected)
			}
		})
	}
}

func TestAccountSettingsBlackholed(t *testing.T) {
	for _, tc := range []struct {
		name    string
		signers []SignerList
		want    *bool
	}{
		{name: "unknown signer lists"},
		{name: "empty signer lists", signers: []SignerList{}, want: new(true)},
		{name: "active signer list", signers: []SignerList{{SignerQuorum: 1}}, want: new(false)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := AccountData{Flags: 0x00100000, RegularKey: "rrrrrrrrrrrrrrrrrrrrBZbvji", SignerLists: tc.signers}
			encoded, err := json.Marshal(data)
			if err != nil {
				t.Fatal(err)
			}
			var roundTrip AccountData
			if err := json.Unmarshal(encoded, &roundTrip); err != nil {
				t.Fatal(err)
			}
			settings := roundTrip.GetSettings(AccountSettingsOptions{})
			if !reflect.DeepEqual(settings.Blackholed, tc.want) {
				t.Errorf("unexpected blackholed setting with %s after round trip", tc.name)
			}
		})
	}
}
