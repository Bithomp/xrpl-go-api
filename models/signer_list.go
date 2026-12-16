package models

import "encoding/json"

// SignerList is an XRP Ledger or Xahau signer list. Raw preserves the original JSON.
type SignerList struct {
	Flags             uint32          `json:"Flags"`
	LedgerEntryType   string          `json:"LedgerEntryType"`
	Owner             string          `json:"Owner,omitempty"`
	OwnerNode         string          `json:"OwnerNode"`
	PreviousTxnID     string          `json:"PreviousTxnID"`
	PreviousTxnLgrSeq uint32          `json:"PreviousTxnLgrSeq"`
	SignerEntries     []SignerEntry   `json:"SignerEntries"`
	SignerListID      uint32          `json:"SignerListID"`
	SignerQuorum      uint32          `json:"SignerQuorum"`
	Index             string          `json:"index,omitempty"`
	LedgerIndex       string          `json:"LedgerIndex,omitempty"`
	Sponsor           string          `json:"Sponsor,omitempty"`
	Raw               json.RawMessage `json:"-"`
}

// SignerEntry wraps a signer in the ledger's SignerEntries array.
type SignerEntry struct {
	SignerEntry SignerEntryData `json:"SignerEntry"`
}

// SignerEntryData identifies a signer and its weight toward the quorum.
type SignerEntryData struct {
	Account       string `json:"Account"`
	SignerWeight  uint16 `json:"SignerWeight"`
	WalletLocator string `json:"WalletLocator,omitempty"`
}

func (list *SignerList) UnmarshalJSON(raw []byte) error {
	type fields SignerList
	var decoded fields
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return err
	}
	decoded.Raw = append(json.RawMessage(nil), raw...)
	*list = SignerList(decoded)
	return nil
}

// canReachQuorum counts the weights of signers outside the known blackhole addresses.
func (list SignerList) canReachQuorum() bool {
	var availableWeight uint64
	for _, entry := range list.SignerEntries {
		signer := entry.SignerEntry
		if !isBlackholeAddress(signer.Account) {
			availableWeight += uint64(signer.SignerWeight)
		}
	}
	return availableWeight >= uint64(list.SignerQuorum)
}

// SignerListFlagOneOwnerCount makes the list count as one item toward the owner reserve.
const SignerListFlagOneOwnerCount uint32 = 0x00010000

// SignerListFlags contains the decoded ledger flags of a signer list.
type SignerListFlags struct {
	OneOwnerCount bool `json:"oneOwnerCount"`
}

// ParseSignerListFlags decodes the flags shared by XRP Ledger and Xahau signer lists.
func ParseSignerListFlags(flags uint32) SignerListFlags {
	return SignerListFlags{OneOwnerCount: HasFlag(flags, SignerListFlagOneOwnerCount)}
}
