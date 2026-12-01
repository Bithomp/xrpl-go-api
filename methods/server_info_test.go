package methods

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

func TestServerInfoResponse(t *testing.T) {
	payload := []byte(`{
		"id": 42,
		"status": "success",
		"type": "response",
		"forwarded": false,
		"api_version": 2,
		"warning": "load",
		"warnings": [{"id": 1001, "message": "fixture warning", "details": {"expected_date": 864030, "expected_date_UTC": "fixture-time"}}],
		"result": {"info": {
			"amendment_blocked": true,
			"build_version": "fixture",
			"closed_ledger": {"age": 4, "base_fee_xrp": 1e-5, "hash": "fixture-hash", "reserve_base_xrp": 1, "reserve_inc_xrp": 0.2, "seq": 100},
			"complete_ledgers": "90-100",
			"hostid": "TEST",
			"io_latency_ms": 1,
			"jq_trans_overflow": "0",
			"last_close": {"converge_time_s": 3.25, "proposers": 10},
			"load": {"job_types": [{"job_type": "clientCommand", "per_second": 2, "peak_time": 4, "avg_time": 1.25, "in_progress": 0}], "threads": 4},
			"load_factor": 1.5,
			"load_factor_local": 1,
			"load_factor_net": 1.25,
			"load_factor_cluster": 1,
			"load_factor_fee_escalation": 1.5,
			"load_factor_fee_queue": 1,
			"load_factor_server": 1.25,
			"network_id": 0,
			"network_ledger": "waiting",
			"peer_disconnects": "2",
			"peer_disconnects_resources": "1",
			"peers": 12,
			"ports": [{"port": "443", "protocol": ["https", "wss"]}],
			"pubkey_node": "fixture-node-key",
			"pubkey_validator": "fixture-validator-key",
			"server_state": "syncing",
			"server_state_duration_us": "2500000",
			"state_accounting": {"syncing": {"duration_us": "2500000", "transitions": "1"}},
			"time": "2026-Nov-29 19:00:00 UTC",
			"uptime": 300,
			"validation_quorum": 8,
			"validator_list_expires": "never",
			"validator_list": {"count": 10, "expiration": "never", "status": "active"}
		}}
	}`)
	var response ServerInfoResponse
	if err := json.Unmarshal(payload, &response); err != nil {
		t.Fatal(err)
	}
	info, err := response.Result.DecodeInfo()
	if err != nil {
		t.Fatal(err)
	}
	if !json.Valid(info.Raw) {
		t.Fatal("server info lost its raw JSON")
	}
	encoded, err := json.Marshal(response)
	if err != nil {
		t.Fatal(err)
	}
	var want, got map[string]any
	if err := json.Unmarshal(payload, &want); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(encoded, &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("server info response changed after JSON round trip: %s", encoded)
	}
}

func TestServerInfoResultMissingInfo(t *testing.T) {
	if _, err := (ServerInfoResult{}).DecodeInfo(); !errors.Is(err, ErrMissingServerInfo) {
		t.Fatalf("expected missing info error, got %v", err)
	}
}
