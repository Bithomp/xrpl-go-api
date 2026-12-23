package network_test

import (
	"encoding/json"
	"errors"
	"strconv"
	"testing"

	"github.com/Bithomp/xrpl-go-api/internal/testledger"
	"github.com/Bithomp/xrpl-go-api/methods"
	"github.com/Bithomp/xrpl-go-api/models"
	"github.com/Bithomp/xrpl-go-api/network"
	"github.com/gorilla/websocket"
)

func TestGetAccountInfo(t *testing.T) {
	const nestedSignersAccount = "rnestedSigners"
	fixture := testledger.New(t, 21337, func(request testledger.Request, conn *websocket.Conn) bool {
		if request.Command != "account_info" {
			return false
		}
		if request.Account == "rmissing" || request.Account == "rmissingStringCode" {
			var code any = 19
			if request.Account == "rmissingStringCode" {
				code = "account_not_found"
			}
			testledger.WriteJSON(t, conn, map[string]any{
				"id": request.ID, "type": "response", "status": "error",
				"error": "actNotFound", "error_code": code, "error_message": "Account not found",
				"api_version": request.APIVersion,
			})
			return true
		}
		if request.Account == "rnoData" {
			testledger.Reply(t, conn, request, map[string]any{"ledger_index": 10})
			return true
		}
		accountData := map[string]any{
			"Account": request.Account, "Balance": "123456789012345678", "Sequence": 3, "HookStateCount": 7,
		}
		result := map[string]any{
			"account_data": accountData,
			"ledger_index": 10, "validated": true,
		}
		if request.SignerLists {
			signer := map[string]any{"SignerEntry": map[string]any{
				"Account": "rsigner", "SignerWeight": 2, "WalletLocator": "locator",
			}}
			signerList := map[string]any{
				"Flags": 0x00010000, "LedgerEntryType": "SignerList", "OwnerNode": "0",
				"SignerListID": 0, "SignerQuorum": 2, "index": "signer-list-index", "FutureField": "preserved",
				"SignerEntries": []map[string]any{signer},
			}
			if request.Account == nestedSignersAccount {
				signerList["Flags"] = 0
				accountData["signer_lists"] = []map[string]any{signerList}
			} else {
				result["signer_lists"] = []map[string]any{signerList}
			}
		}
		testledger.WriteJSON(t, conn, map[string]any{
			"id": request.ID, "type": "response", "status": "success", "result": result,
			"api_version": request.APIVersion, "forwarded": false, "warning": "fixture warning",
		})
		return true
	})
	client, err := network.NewClient([]network.Endpoint{{URL: fixture.URL}}, network.ClientOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Disconnect)
	ctx := testledger.Context(t)
	option := methods.AccountInfoOptions{}
	if _, err := client.GetAccountInfo(ctx, "raccount", option, option); !errors.Is(err, network.ErrTooManyParameters) {
		t.Fatalf("expected too many options error, got %v", err)
	}
	if _, err := client.GetAccountInfo(ctx, " "); !errors.Is(err, methods.ErrAccountRequired) {
		t.Fatalf("expected account required error, got %v", err)
	}
	if _, err := client.GetAccountInfo(ctx, "raccount"); !errors.Is(err, network.ErrDisconnected) {
		t.Fatalf("expected disconnected error, got %v", err)
	}
	if err := client.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	testledger.NextRequest(t, fixture, "server_info")
	testledger.NextRequest(t, fixture, "subscribe")
	info, err := client.GetAccountInfo(ctx, "raccount")
	if err != nil {
		t.Fatal(err)
	}
	if request := testledger.NextRequest(t, fixture, "account_info"); string(request.LedgerIndex) != `"validated"` || request.Account != "raccount" {
		t.Fatalf("unexpected account request: %#v", request)
	}
	if !info.Validated || info.LedgerIndex != 10 || info.AccountData.Balance != "123456789012345678" || info.AccountData.Sequence != 3 {
		t.Fatalf("unexpected account info: %+v", info)
	}
	var connection *network.Connection
	for _, account := range []string{"raccount", nestedSignersAccount} {
		data, err := client.GetAccountInfoData(ctx, account, methods.AccountInfoOptions{
			LedgerIndex: models.LedgerIndexNumber(10), SignerLists: true, Connection: connection,
		})
		if err != nil {
			t.Fatal(err)
		}
		if request := testledger.NextRequest(t, fixture, "account_info"); string(request.LedgerIndex) != "10" || !request.SignerLists {
			t.Fatalf("unexpected account request: %#v", request)
		}
		var raw struct{ HookStateCount int }
		if err := json.Unmarshal(data.Raw, &raw); err != nil || raw.HookStateCount != 7 || len(data.SignerLists) != 1 {
			t.Fatalf("account data lost extension fields or signer lists: %+v", data)
		}
		list := data.SignerLists[0]
		if list.SignerQuorum != 2 || list.OwnerNode != "0" || list.Index != "signer-list-index" || len(list.SignerEntries) != 1 {
			t.Fatalf("unexpected signer list: %+v", list)
		}
		if entry := list.SignerEntries[0].SignerEntry; entry.Account != "rsigner" || entry.SignerWeight != 2 || entry.WalletLocator != "locator" {
			t.Fatalf("unexpected signer entry: %+v", entry)
		}
		if flags := models.ParseSignerListFlags(list.Flags); flags.OneOwnerCount != (account != nestedSignersAccount) {
			t.Fatalf("unexpected signer list flags for %s: %+v", account, flags)
		}
		var rawList struct{ FutureField string }
		if err := json.Unmarshal(list.Raw, &rawList); err != nil || rawList.FutureField != "preserved" {
			t.Fatalf("signer list lost extension fields: %s", list.Raw)
		}
	}
	hashRequest := methods.AccountInfoRequest{Account: "raccount", LedgerIndex: models.LedgerIndexNumber(10), LedgerHash: "ledger-hash"}
	var response struct{ methods.AccountInfoResponse }
	if err := client.Connections()[0].Request(ctx, hashRequest.BaseRequest(), &response); err != nil {
		t.Fatal(err)
	}
	request := testledger.NextRequest(t, fixture, "account_info")
	if request.LedgerHash != "ledger-hash" || request.LedgerIndex != nil {
		t.Fatalf("unexpected hash request: %#v", request)
	}
	if string(response.ID) != strconv.FormatUint(request.ID, 10) || response.Type != "response" || response.Status != "success" ||
		response.APIVersion != request.APIVersion || response.Forwarded == nil || *response.Forwarded || response.Warning != "fixture warning" {
		t.Fatalf("unexpected account info response metadata: %+v", response.BaseResponse)
	}
	if response.Result.AccountData == nil || response.Result.AccountData.Account != request.Account || !response.Result.Validated {
		t.Fatalf("unexpected account info result: %+v", response.Result)
	}

	var rawResponse models.BaseResponse
	if err := client.Connections()[0].Request(ctx, hashRequest.BaseRequest(), &rawResponse); err != nil {
		t.Fatal(err)
	}
	testledger.NextRequest(t, fixture, "account_info")
	var result methods.AccountInfo
	if err := json.Unmarshal(rawResponse.Result, &result); err != nil {
		t.Fatal(err)
	}
	if result.AccountData == nil || result.AccountData.Account != hashRequest.Account {
		t.Fatalf("unexpected raw account info result: %s", rawResponse.Result)
	}

	requester := struct{ methods.Requester }{client.Connections()[0]}
	if _, err := client.GetAccountInfo(ctx, "raccount", methods.AccountInfoOptions{LedgerIndex: models.LedgerCurrent, Queue: true, Connection: requester}); err != nil {
		t.Fatal(err)
	}
	if request := testledger.NextRequest(t, fixture, "account_info"); string(request.LedgerIndex) != `"current"` || !request.Queue {
		t.Fatalf("unexpected queue request: %#v", request)
	}

	for _, tc := range []struct{ account, code string }{
		{"rmissing", "19"},
		{"rmissingStringCode", "account_not_found"},
	} {
		_, err := client.GetAccountInfoData(ctx, tc.account)
		var responseErr *network.ResponseError
		if !errors.As(err, &responseErr) {
			t.Fatalf("expected typed ledger error, got %v", err)
		}
		request := testledger.NextRequest(t, fixture, "account_info")
		want := methods.ErrorResponse{
			ID: int(request.ID), Status: "error", Type: "response", ApiVersion: int16(request.APIVersion),
			Error: "actNotFound", ErrorCode: tc.code, ErrorMessage: "Account not found",
		}
		if responseErr.Response != want || err.Error() != "actNotFound: Account not found" {
			t.Fatalf("unexpected ledger error: %+v (%v)", responseErr.Response, err)
		}
	}
	if _, err := client.GetAccountInfo(ctx, "rnoData"); !errors.Is(err, methods.ErrMissingAccountData) {
		t.Fatalf("expected missing account data error, got %v", err)
	}
}

func TestIsActivated(t *testing.T) {
	for name, id := range map[string]models.NetworkID{"XRPL": models.NetworkXRPL, "Xahau": models.NetworkXahau} {
		t.Run(name, func(t *testing.T) {
			fixture := testledger.New(t, id, func(request testledger.Request, conn *websocket.Conn) bool {
				if request.Command != "account_info" {
					return false
				}
				switch request.Account {
				case "ractive":
					testledger.Reply(t, conn, request, map[string]any{"account_data": map[string]any{"Account": request.Account}})
				case "rmissing", "rmalformed":
					errorName := "actNotFound"
					if request.Account == "rmalformed" {
						errorName = "actMalformed"
					}
					testledger.WriteJSON(t, conn, map[string]any{
						"id": request.ID, "type": "response", "status": "error", "error": errorName,
					})
				default:
					testledger.Reply(t, conn, request, map[string]any{})
				}
				return true
			})
			client, err := network.NewClient([]network.Endpoint{{URL: fixture.URL}}, network.ClientOptions{})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(client.Disconnect)
			ctx := testledger.Context(t)
			if err := client.Connect(ctx); err != nil {
				t.Fatal(err)
			}

			if active, err := client.IsActivated(ctx, "ractive"); !active || err != nil {
				t.Fatalf("active account: got (%t, %v), want (true, nil)", active, err)
			}
			if active, err := client.IsActivated(ctx, "rmissing"); active || err != nil {
				t.Fatalf("missing account: got (%t, %v), want (false, nil)", active, err)
			}
			active, err := client.IsActivated(ctx, "rmalformed")
			var responseErr *network.ResponseError
			if active || !errors.As(err, &responseErr) || responseErr.Response.Error != "actMalformed" {
				t.Fatalf("malformed account: got (%t, %v), want (false, actMalformed)", active, err)
			}
			if active, err := client.IsActivated(ctx, "rnoData"); active || !errors.Is(err, methods.ErrMissingAccountData) {
				t.Fatalf("missing account data: got (%t, %v), want (false, ErrMissingAccountData)", active, err)
			}
		})
	}
}

func TestGetAccountInfoBlackholed(t *testing.T) {
	const account = "rBiGVAULtVEc2yMnop587w5pgiZ7EWAyUj"
	const signerEntries = `[
		{"SignerEntry":{"Account":"rrrrrrrrrrrrrrrrrrrrrhoLvTp","SignerWeight":2}},
		{"SignerEntry":{"Account":"rsA2LpzuawewSBQXkiju3YQTMzW13pAAdW","SignerWeight":1}}
	]`
	const unreachable = `[{"LedgerEntryType":"SignerList","SignerQuorum":3,"SignerEntries":` + signerEntries + `}]`
	const reachable = `[{"LedgerEntryType":"SignerList","SignerQuorum":1,"SignerEntries":` + signerEntries + `}]`
	for _, tc := range []struct {
		name          string
		requestLists  bool
		responseLists string
		nested        bool
		wantListCount int
		want          *bool
	}{
		{name: "signer lists not requested"},
		{name: "requested signer lists omitted", requestLists: true},
		{name: "requested signer lists null", requestLists: true, responseLists: "null"},
		{name: "empty top-level signer lists", requestLists: true, responseLists: "[]", want: new(true)},
		{name: "empty nested signer lists", requestLists: true, responseLists: "[]", nested: true, want: new(true)},
		{name: "unreachable top-level quorum", requestLists: true, responseLists: unreachable, wantListCount: 1, want: new(true)},
		{name: "reachable nested quorum", requestLists: true, responseLists: reachable, nested: true, wantListCount: 1, want: new(false)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture := testledger.New(t, 21337, func(request testledger.Request, conn *websocket.Conn) bool {
				if request.Command != "account_info" {
					return false
				}
				accountData := map[string]any{
					"Account": account, "Flags": 0x00100000, "RegularKey": "rrrrrrrrrrrrrrrrrrrrBZbvji",
				}
				result := map[string]any{"account_data": accountData}
				if tc.responseLists != "" {
					fields := result
					if tc.nested {
						fields = accountData
					}
					fields["signer_lists"] = json.RawMessage(tc.responseLists)
				}
				testledger.Reply(t, conn, request, result)
				return true
			})
			client, err := network.NewClient([]network.Endpoint{{URL: fixture.URL}}, network.ClientOptions{})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(client.Disconnect)
			ctx := testledger.Context(t)
			if err := client.Connect(ctx); err != nil {
				t.Fatal(err)
			}
			testledger.NextRequest(t, fixture, "server_info")
			testledger.NextRequest(t, fixture, "subscribe")
			data, err := client.GetAccountInfoData(ctx, account, methods.AccountInfoOptions{SignerLists: tc.requestLists})
			if err != nil {
				t.Fatal(err)
			}
			if request := testledger.NextRequest(t, fixture, "account_info"); request.SignerLists != tc.requestLists {
				t.Fatalf("request signer_lists = %t, want %t", request.SignerLists, tc.requestLists)
			}
			got := data.GetSettings(models.AccountSettingsOptions{Network: models.NetworkXahau}).Blackholed
			if tc.want == nil {
				if data.SignerLists != nil || got != nil {
					t.Fatal("expected nil signer lists and an unset Blackholed setting")
				}
				return
			}
			if data.SignerLists == nil || len(data.SignerLists) != tc.wantListCount {
				t.Fatalf("signer lists = %#v, want a slice with %d entries", data.SignerLists, tc.wantListCount)
			}
			if got == nil {
				t.Fatalf("Blackholed is unset, want %t", *tc.want)
			}
			if *got != *tc.want {
				t.Fatalf("Blackholed = %t, want %t", *got, *tc.want)
			}
		})
	}
}

func TestAccountInfoFailover(t *testing.T) {
	failed := testledger.New(t, 0, func(request testledger.Request, conn *websocket.Conn) bool {
		if request.Command == "account_info" {
			testledger.Close(t, conn)
			return true
		}
		return false
	})
	available := testledger.New(t, 0, func(request testledger.Request, conn *websocket.Conn) bool {
		if request.Command == "account_info" {
			testledger.Reply(t, conn, request, map[string]any{"account_data": map[string]any{"Account": request.Account}})
			return true
		}
		return false
	})
	client, err := network.NewClient([]network.Endpoint{{URL: failed.URL}, {URL: available.URL}}, network.ClientOptions{LoadBalancing: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Disconnect)
	ctx := testledger.Context(t)
	if err := client.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	for _, fixture := range []*testledger.Server{failed, available} {
		testledger.NextRequest(t, fixture, "server_info")
		testledger.NextRequest(t, fixture, "subscribe")
	}
	connection := client.Connections()[1]
	if _, err := client.GetAccountInfo(ctx, "raccount", methods.AccountInfoOptions{Connection: connection}); err != nil {
		t.Fatal(err)
	}
	testledger.NextRequest(t, available, "account_info")
	select {
	case request := <-failed.Requests:
		t.Fatalf("request with explicit connection reached another endpoint: %#v", request)
	default:
	}
	if _, err := client.GetAccountInfo(ctx, "raccount"); err != nil {
		t.Fatal(err)
	}
	for _, fixture := range []*testledger.Server{failed, available} {
		testledger.NextRequest(t, fixture, "account_info")
	}
}
