package models

// LedgerIndex identifies a ledger by sequence number or string selector.
type LedgerIndex interface {
	ledgerIndex()
}

// LedgerIndexNumber is an unsigned ledger sequence number.
type LedgerIndexNumber uint32

func (LedgerIndexNumber) ledgerIndex() {}

// LedgerIndexString is a string selector for a ledger.
type LedgerIndexString string

func (LedgerIndexString) ledgerIndex() {}

const (
	LedgerValidated LedgerIndexString = "validated"
	LedgerClosed    LedgerIndexString = "closed"
	LedgerCurrent   LedgerIndexString = "current"
)
