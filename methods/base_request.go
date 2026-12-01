// Package methods defines the requests and results for ledger commands.
package methods

import "context"

// BaseRequest is a ledger command with its top-level parameters.
type BaseRequest struct {
	Command    string
	Params     map[string]any
	APIVersion int // A positive value overrides the connection's default for this request.
}

// Requester sends a ledger request and decodes the full reply into response, which may be nil.
type Requester interface {
	Request(ctx context.Context, request BaseRequest, response any) error
}
