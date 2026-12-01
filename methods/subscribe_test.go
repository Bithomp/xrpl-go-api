package methods

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/Bithomp/xrpl-go-api/models"
)

func TestSubscribeResponse(t *testing.T) {
	const offerJSON = `{"Account":"rfixture","TakerGets":"1000000","TakerPays":{"currency":"USD","issuer":"rissuer","value":"2.5"}}`
	offer := models.Offer{
		Account:   "rfixture",
		TakerGets: json.RawMessage(`"1000000"`),
		TakerPays: json.RawMessage(`{"currency":"USD","issuer":"rissuer","value":"2.5"}`),
	}
	xahau, xrpl := models.NetworkXahauMainnet, models.NetworkXRPLMainnet
	var response SubscribeResponse
	for _, tt := range []struct {
		name    string
		payload string
		want    SubscribeResult
	}{
		{
			name:    "ledger",
			payload: `{"ledger_index":10,"fee_base":12,"network_id":21337}`,
			want:    SubscribeResult{LedgerStream: &models.LedgerStream{LedgerIndex: 10, FeeBase: 12, NetworkID: &xahau}},
		},
		{
			name:    "bare snapshot",
			payload: `[` + offerJSON + `]`,
			want:    SubscribeResult{Offers: BooksSnapshot{offer}},
		},
		{
			name:    "combined ledger and offers",
			payload: `{"ledger_index":20,"network_id":0,"offers":[` + offerJSON + `]}`,
			want: SubscribeResult{
				LedgerStream: &models.LedgerStream{LedgerIndex: 20, NetworkID: &xrpl},
				Offers:       BooksSnapshot{offer},
			},
		},
		{
			name:    "bid and ask snapshot",
			payload: `{"bids":[` + offerJSON + `],"asks":[]}`,
			want:    SubscribeResult{Bids: BooksSnapshot{offer}, Asks: BooksSnapshot{}},
		},
		{name: "empty snapshot", payload: `[]`, want: SubscribeResult{Offers: BooksSnapshot{}}},
		{name: "empty result", payload: `{}`, want: SubscribeResult{}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			payload := []byte(`{"id":42,"status":"success","type":"response","result":` + tt.payload + `}`)
			if err := json.Unmarshal(payload, &response); err != nil {
				t.Fatal(err)
			}
			if string(response.ID) != "42" || response.Status != "success" || response.Type != "response" {
				t.Fatalf("unexpected response metadata: %+v", response.BaseResponse)
			}
			if !reflect.DeepEqual(response.Result, tt.want) {
				t.Fatalf("unexpected subscribe result: %+v, want %+v", response.Result, tt.want)
			}
		})
	}
}
