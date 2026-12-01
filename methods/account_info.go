package methods

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/Bithomp/xrpl-go-api/models"
)

var (
	ErrAccountRequired    = errors.New("account is required")
	ErrMissingAccountData = errors.New("account_info response has no account data")
)

// AccountInfoRequest contains the parameters for the account_info command.
type AccountInfoRequest struct {
	Account     string
	LedgerIndex models.LedgerIndex
	LedgerHash  string
	SignerLists bool
	Queue       bool
}

// BaseRequest builds an account_info request, defaulting to the validated ledger.
func (r AccountInfoRequest) BaseRequest() BaseRequest {
	params := map[string]any{"account": r.Account, "signer_lists": r.SignerLists}
	switch {
	case r.LedgerHash != "":
		params["ledger_hash"] = r.LedgerHash
	case r.LedgerIndex != nil:
		params["ledger_index"] = r.LedgerIndex
	default:
		params["ledger_index"] = models.LedgerValidated
	}
	if r.Queue {
		params["queue"] = true
	}
	return BaseRequest{Command: "account_info", Params: params}
}

// AccountInfoOptions configures a client account query.
type AccountInfoOptions struct {
	LedgerIndex models.LedgerIndex
	LedgerHash  string
	SignerLists bool
	Queue       bool
	Connection  Requester // Optional explicit endpoint override.
}

// PrepareRequest checks the account and builds the command for a client query.
func (o AccountInfoOptions) PrepareRequest(account string) (BaseRequest, error) {
	if strings.TrimSpace(account) == "" {
		return BaseRequest{}, ErrAccountRequired
	}
	request := AccountInfoRequest{
		Account:     account,
		LedgerIndex: o.LedgerIndex,
		LedgerHash:  o.LedgerHash,
		SignerLists: o.SignerLists,
		Queue:       o.Queue,
	}
	return request.BaseRequest(), nil
}

// AccountInfoResponse is the full account_info response envelope.
type AccountInfoResponse struct {
	models.BaseResponse
	Result AccountInfo `json:"result,omitzero"`
}

// AccountInfo is the result of the account_info command.
type AccountInfo struct {
	AccountData        *models.AccountData `json:"account_data"`
	LedgerHash         string              `json:"ledger_hash,omitempty"`
	LedgerIndex        uint32              `json:"ledger_index,omitempty"`
	LedgerCurrentIndex uint32              `json:"ledger_current_index,omitempty"`
	Validated          bool                `json:"validated"`
	SignerLists        []models.SignerList `json:"signer_lists,omitzero"`
	QueueData          json.RawMessage     `json:"queue_data,omitempty"`
}

// Normalize checks for account data and copies top-level signer lists into it.
func (r *AccountInfo) Normalize() error {
	if r.AccountData == nil || r.AccountData.Account == "" {
		return ErrMissingAccountData
	}
	if r.SignerLists != nil {
		r.AccountData.SignerLists = r.SignerLists
	}
	return nil
}
