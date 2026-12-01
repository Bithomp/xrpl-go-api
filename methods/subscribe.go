package methods

import (
	"bytes"
	"encoding/json"

	"github.com/Bithomp/xrpl-go-api/models"
)

// SubscribeResponse is the reply to a subscribe request.
type SubscribeResponse struct {
	models.BaseResponse
	Result SubscribeResult `json:"result"`
}

// BooksSnapshot contains the offers returned for an order book.
type BooksSnapshot []models.Offer

// SubscribeResult contains ledger details and book snapshots when requested.
// A bare snapshot array is decoded into Offers.
type SubscribeResult struct {
	*models.LedgerStream
	Offers BooksSnapshot `json:"offers,omitzero"`
	Bids   BooksSnapshot `json:"bids,omitzero"`
	Asks   BooksSnapshot `json:"asks,omitzero"`
}

func (r *SubscribeResult) UnmarshalJSON(data []byte) error {
	type fields SubscribeResult
	var decoded fields
	data = bytes.TrimSpace(data)
	if len(data) > 0 && data[0] == '[' {
		if err := json.Unmarshal(data, &decoded.Offers); err != nil {
			return err
		}
	} else if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	*r = SubscribeResult(decoded)
	return nil
}
