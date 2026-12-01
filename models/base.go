package models

import "encoding/json"

// Warning is a warning returned by a ledger server.
type Warning struct {
	ID      int                        `json:"id"`
	Message string                     `json:"message"`
	Details map[string]json.RawMessage `json:"details,omitempty"`
}

// BaseResponse holds shared ledger response metadata and an untyped result.
type BaseResponse struct {
	ID         json.RawMessage `json:"id,omitempty"` // The request ID can be a number or a string.
	Status     string          `json:"status,omitempty"`
	Type       string          `json:"type"`
	Result     json.RawMessage `json:"result,omitempty"`
	Warning    string          `json:"warning,omitempty"`
	Warnings   []Warning       `json:"warnings,omitempty"`
	Forwarded  *bool           `json:"forwarded,omitempty"`
	APIVersion int             `json:"api_version,omitempty"`
}
