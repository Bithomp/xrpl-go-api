package models

// LedgerStream describes a ledgerClosed notification for a newly validated ledger.
type LedgerStream struct {
	Type             string     `json:"type"`
	FeeBase          uint64     `json:"fee_base"`          // Reference transaction fee in native drops.
	FeeRef           *uint32    `json:"fee_ref,omitempty"` // Legacy reference fee units.
	LedgerHash       string     `json:"ledger_hash"`
	LedgerIndex      uint32     `json:"ledger_index"`
	LedgerTime       uint32     `json:"ledger_time"`  // Seconds since the Ripple Epoch.
	ReserveBase      uint64     `json:"reserve_base"` // Minimum account reserve in native drops.
	ReserveInc       uint64     `json:"reserve_inc"`  // Owner reserve per object in native drops.
	TxnCount         uint32     `json:"txn_count"`
	ValidatedLedgers string     `json:"validated_ledgers,omitempty"`
	NetworkID        *NetworkID `json:"network_id,omitempty"`
}
