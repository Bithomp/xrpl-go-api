package models

import (
	"encoding/json"
	"errors"
	"fmt"
)

const (
	CTIDPrefix = 0xC0
	CTIDLength = 16

	ctidPrefixShift = 56
	ctidPrefixMask  = 0xF0 // The first byte's low nibble belongs to the ledger index.
)

var (
	ErrInvalidLedgerIndex = errors.New("invalid ledger index")
	ErrInvalidCTID        = errors.New("invalid CTID")
)

// TransactionStream is a transaction notification from an XRP Ledger or Xahau
// subscription. API v1 uses Transaction and API v2 uses TxJSON. Transaction
// and metadata objects are kept as JSON because their fields vary by transaction
// type and network.
type TransactionStream struct {
	Status              string          `json:"status"`
	Type                string          `json:"type"`
	CloseTimeISO        string          `json:"close_time_iso,omitempty"`
	EngineResult        string          `json:"engine_result"`
	EngineResultCode    int             `json:"engine_result_code"`
	EngineResultMessage string          `json:"engine_result_message"`
	Hash                string          `json:"hash,omitempty"`
	LedgerCurrentIndex  uint32          `json:"ledger_current_index,omitempty"`
	LedgerHash          string          `json:"ledger_hash,omitempty"`
	LedgerIndex         uint32          `json:"ledger_index,omitempty"`
	Meta                json.RawMessage `json:"meta,omitempty"`
	Metadata            json.RawMessage `json:"metadata,omitempty"`
	TxJSON              json.RawMessage `json:"tx_json,omitempty"`
	Transaction         json.RawMessage `json:"transaction,omitempty"`
	Validated           bool            `json:"validated,omitempty"`
	Warnings            []Warning       `json:"warnings,omitempty"`
}

// TransactionHash returns the hash from an API v1 or v2 transaction notification.
// It returns an empty string when no hash is available.
func (tx *TransactionStream) TransactionHash() string {
	if tx.Hash != "" {
		return tx.Hash
	}
	if len(tx.Transaction) == 0 {
		return ""
	}
	var transaction struct {
		Hash string `json:"hash"`
	}
	if err := json.Unmarshal(tx.Transaction, &transaction); err != nil {
		return ""
	}
	return transaction.Hash
}

func EncodeCTID(ledgerIndex uint32, txIndex uint16, networkID NetworkID) (string, error) {
	if ledgerIndex > 0x0FFFFFFF {
		return "", ErrInvalidLedgerIndex
	}
	ctidValue := CTIDPrefix<<ctidPrefixShift | uint64(ledgerIndex)<<32 | uint64(txIndex)<<16 | uint64(networkID)

	hex := fmt.Sprintf("%X", ctidValue)

	return hex, nil
}

func DecodeCTID(ctid string) (ledgerIndex uint32, txIndex uint16, networkID NetworkID, err error) {
	if len(ctid) != CTIDLength {
		return 0, 0, 0, ErrInvalidCTID
	}

	var ctidValue uint64
	_, err = fmt.Sscanf(ctid, "%X", &ctidValue)
	if err != nil {
		return 0, 0, 0, err
	}

	if (ctidValue>>ctidPrefixShift)&ctidPrefixMask != CTIDPrefix {
		return 0, 0, 0, ErrInvalidCTID
	}

	ledgerIndex = uint32((ctidValue >> 32) & 0xFFFFFFF)
	txIndex = uint16((ctidValue >> 16) & 0xFFFF)
	networkID = NetworkID(ctidValue)

	return ledgerIndex, txIndex, networkID, nil
}
