package models

import "encoding/json"

// Offer is a ledger offer, including optional funding details from a book snapshot.
// Amounts retain their JSON representation for native, issued, and MPT currencies.
type Offer struct {
	Account           string          `json:"Account"`
	BookDirectory     string          `json:"BookDirectory"`
	BookNode          string          `json:"BookNode"`
	Flags             uint32          `json:"Flags"`
	LedgerEntryType   string          `json:"LedgerEntryType"`
	OwnerNode         string          `json:"OwnerNode"`
	PreviousTxnID     string          `json:"PreviousTxnID,omitempty"`
	PreviousTxnLgrSeq uint32          `json:"PreviousTxnLgrSeq,omitempty"`
	Sequence          uint32          `json:"Sequence"`
	TakerGets         json.RawMessage `json:"TakerGets"`
	TakerPays         json.RawMessage `json:"TakerPays"`
	Expiration        *uint32         `json:"Expiration,omitempty"`
	DomainID          string          `json:"DomainID,omitempty"`
	AdditionalBooks   json.RawMessage `json:"AdditionalBooks,omitempty"`
	Index             string          `json:"index,omitempty"`
	OwnerFunds        string          `json:"owner_funds,omitempty"`
	Quality           string          `json:"quality,omitempty"`
	TakerGetsFunded   json.RawMessage `json:"taker_gets_funded,omitempty"`
	TakerPaysFunded   json.RawMessage `json:"taker_pays_funded,omitempty"`
}
