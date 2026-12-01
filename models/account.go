package models

import "encoding/json"

// AccountData is the account's ledger object. Balance is in drops, and Raw
// preserves network-specific and future fields.
type AccountData struct {
	Account           string          `json:"Account"`
	Balance           string          `json:"Balance"`
	Flags             uint32          `json:"Flags"`
	Sequence          uint32          `json:"Sequence"`
	OwnerCount        uint32          `json:"OwnerCount"`
	LedgerEntryType   string          `json:"LedgerEntryType"`
	PreviousTxnID     string          `json:"PreviousTxnID,omitempty"`
	PreviousTxnLgrSeq uint32          `json:"PreviousTxnLgrSeq,omitempty"`
	Index             string          `json:"index,omitempty"`
	AccountTxnID      string          `json:"AccountTxnID,omitempty"`
	EmailHash         string          `json:"EmailHash,omitempty"`
	MessageKey        string          `json:"MessageKey,omitempty"`
	Domain            string          `json:"Domain,omitempty"`
	TransferRate      *uint32         `json:"TransferRate,omitempty"`
	TickSize          *uint8          `json:"TickSize,omitempty"`
	RegularKey        string          `json:"RegularKey,omitempty"`
	NFTokenMinter     string          `json:"NFTokenMinter,omitempty"`
	WalletLocator     string          `json:"WalletLocator,omitempty"`
	SignerLists       []SignerList    `json:"signer_lists,omitzero"`
	Raw               json.RawMessage `json:"-"`
}

func (data *AccountData) UnmarshalJSON(raw []byte) error {
	type fields AccountData
	var decoded fields
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return err
	}
	decoded.Raw = append(json.RawMessage(nil), raw...)
	*data = AccountData(decoded)
	return nil
}
