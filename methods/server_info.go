package methods

import (
	"encoding/json"
	"errors"

	"github.com/Bithomp/xrpl-go-api/models"
)

var ErrMissingServerInfo = errors.New("server_info response has no info")

// NewServerInfoRequest builds the server_info command.
func NewServerInfoRequest() BaseRequest {
	return BaseRequest{Command: "server_info"}
}

// ServerInfoOptions selects the endpoint for a server_info request.
type ServerInfoOptions struct {
	URL        string
	Type       string    // Comma-separated endpoint tags. Prefix a tag with ! to exclude it.
	Connection Requester // Overrides URL and type selection.
}

// ServerInfo describes a ledger server. Raw preserves the original info object.
type ServerInfo struct {
	AmendmentBlocked         *bool                      `json:"amendment_blocked,omitempty"`
	BuildVersion             string                     `json:"build_version"`
	ClioVersion              string                     `json:"clio_version,omitempty"`
	ClosedLedger             *ServerInfoLedger          `json:"closed_ledger,omitempty"`
	CompleteLedgers          string                     `json:"complete_ledgers"`
	HostID                   string                     `json:"hostid"`
	IOLatencyMS              uint64                     `json:"io_latency_ms"`
	JQTransOverflow          string                     `json:"jq_trans_overflow"`
	LastClose                *ServerLastClose           `json:"last_close,omitempty"`
	Load                     *ServerLoad                `json:"load,omitempty"`
	LoadFactor               *float64                   `json:"load_factor,omitempty"`
	LoadFactorLocal          *float64                   `json:"load_factor_local,omitempty"`
	LoadFactorNet            *float64                   `json:"load_factor_net,omitempty"`
	LoadFactorCluster        *float64                   `json:"load_factor_cluster,omitempty"`
	LoadFactorFeeEscalation  *float64                   `json:"load_factor_fee_escalation,omitempty"`
	LoadFactorFeeQueue       *float64                   `json:"load_factor_fee_queue,omitempty"`
	LoadFactorServer         *float64                   `json:"load_factor_server,omitempty"`
	NetworkID                *models.NetworkID          `json:"network_id,omitempty"`
	NetworkLedger            string                     `json:"network_ledger,omitempty"`
	PeerDisconnects          string                     `json:"peer_disconnects,omitempty"`
	PeerDisconnectsResources string                     `json:"peer_disconnects_resources,omitempty"`
	Peers                    uint32                     `json:"peers"`
	Ports                    []ServerPort               `json:"ports"`
	PubKeyNode               string                     `json:"pubkey_node"`
	PubKeyValidator          string                     `json:"pubkey_validator,omitempty"`
	ServerState              string                     `json:"server_state"`
	ServerStateDurationUS    string                     `json:"server_state_duration_us"`
	StateAccounting          map[string]StateAccounting `json:"state_accounting"`
	Time                     string                     `json:"time"`
	Uptime                   uint64                     `json:"uptime"`
	ValidatedLedger          *ServerInfoLedger          `json:"validated_ledger,omitempty"`
	ValidationQuorum         uint32                     `json:"validation_quorum"`
	ValidatorListExpires     string                     `json:"validator_list_expires,omitempty"`
	ValidatorList            *ServerValidatorList       `json:"validator_list,omitempty"`
	Raw                      json.RawMessage            `json:"-"`
}

// ServerInfoLedger describes a validated or closed ledger and its fee schedule.
type ServerInfoLedger struct {
	Age            int64   `json:"age"`
	BaseFeeXRP     float64 `json:"base_fee_xrp"`
	Hash           string  `json:"hash"`
	ReserveBaseXRP float64 `json:"reserve_base_xrp"`
	ReserveIncXRP  float64 `json:"reserve_inc_xrp"`
	Seq            uint32  `json:"seq"`
}

// ServerLastClose reports the last consensus duration and proposer count.
type ServerLastClose struct {
	ConvergeTimeS float64 `json:"converge_time_s"`
	Proposers     uint32  `json:"proposers"`
}

// ServerLoad contains the admin-only job queue statistics.
type ServerLoad struct {
	JobTypes []JobType `json:"job_types"`
	Threads  uint32    `json:"threads"`
}

// JobType describes the server's workload for one kind of job.
type JobType struct {
	JobType    string   `json:"job_type"`
	PerSecond  float64  `json:"per_second"`
	PeakTime   *float64 `json:"peak_time,omitempty"`
	AvgTime    *float64 `json:"avg_time,omitempty"`
	InProgress *uint32  `json:"in_progress,omitempty"`
}

// ServerPort describes a listening port and its supported protocols.
type ServerPort struct {
	Port     string   `json:"port"`
	Protocol []string `json:"protocol"`
}

// StateAccounting records how often and for how long the server was in a state.
type StateAccounting struct {
	DurationUS  string `json:"duration_us"`
	Transitions string `json:"transitions"`
}

// ServerValidatorList describes the server's validator list.
type ServerValidatorList struct {
	Count      uint32 `json:"count"`
	Expiration string `json:"expiration"`
	Status     string `json:"status"`
}

func (info *ServerInfo) UnmarshalJSON(raw []byte) error {
	type fields ServerInfo
	var decoded fields
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return err
	}
	decoded.Raw = append(json.RawMessage(nil), raw...)
	*info = ServerInfo(decoded)
	return nil
}

// ServerInfoResponse is the full server_info response envelope.
type ServerInfoResponse struct {
	models.BaseResponse
	Result ServerInfoResult `json:"result"`
}

// ServerInfoResult contains the info object returned by the server_info command.
type ServerInfoResult struct {
	Info *ServerInfo `json:"info"`
}

// DecodeInfo returns the decoded info object from a server_info result.
func (r ServerInfoResult) DecodeInfo() (ServerInfo, error) {
	if r.Info == nil {
		return ServerInfo{}, ErrMissingServerInfo
	}
	return *r.Info, nil
}
