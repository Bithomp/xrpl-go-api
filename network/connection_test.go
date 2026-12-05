package network

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/Bithomp/xrpl-go-api/internal/testledger"
	"github.com/Bithomp/xrpl-go-api/methods"
	"github.com/Bithomp/xrpl-go-api/models"
	"github.com/gorilla/websocket"
)

func startConnection(t *testing.T, fixture *testledger.Server, options ConnectionOptions) *Connection {
	t.Helper()
	connection, err := NewConnection(Endpoint{URL: fixture.URL}, options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(connection.Disconnect)
	if err := connection.Connect(testledger.Context(t)); err != nil {
		t.Fatal(err)
	}
	testledger.NextRequest(t, fixture, "server_info")
	if request := testledger.NextRequest(t, fixture, "subscribe"); !reflect.DeepEqual(request.Streams, []string{"ledger"}) {
		t.Fatalf("initial streams: %v", request.Streams)
	}
	return connection
}

func receiveEvent(t *testing.T, subscription *Subscription, kind string) Event {
	t.Helper()
	select {
	case event := <-subscription.Events():
		if event.Type != kind {
			t.Fatalf("got event %q, want %q", event.Type, kind)
		}
		return event
	case <-time.After(time.Second):
		t.Fatalf("no %s event", kind)
		return Event{}
	}
}

func TestConnectionSubscriptions(t *testing.T) {
	const account = "rwatched"
	fixture := testledger.New(t, 0, func(request testledger.Request, conn *websocket.Conn) bool {
		if request.Command == "subscribe" && len(request.Streams) == 1 && request.Streams[0] == StreamLedger {
			testledger.WriteJSON(t, conn, map[string]any{"type": "ledgerClosed", "ledger_index": 10, "txn_count": 2})
			testledger.Reply(t, conn, request, map[string]any{"ledger_index": 10, "network_id": 0})
			return true
		}
		if request.Command != "emit" {
			return false
		}
		testledger.WriteJSON(t, conn, map[string]any{
			"type": "ledgerClosed", "ledger_index": 15, "ledger_hash": "fixture-hash", "ledger_time": 123,
			"fee_base": 10, "fee_ref": 10, "reserve_base": uint64(5_000_000_000), "reserve_inc": 200_000,
			"txn_count": 7, "validated_ledgers": "1-5,10-15", "network_id": 0,
		})
		for range 10 {
			testledger.WriteJSON(t, conn, map[string]any{
				"type": "transaction", "validated": true, "transaction": map[string]any{"Account": "runrelated"},
				"meta": map[string]any{"AffectedNodes": []any{map[string]any{"FinalFields": map[string]any{"Owner": account}}}},
			})
		}
		testledger.Reply(t, conn, request, nil)
		return true
	})
	c := startConnection(t, fixture, ConnectionOptions{SubscriptionBuffer: 1})
	if state := c.LedgerState(); state.Type != EventLedgerClosed || state.TxnCount != 2 || state.FeeRef != nil {
		t.Fatalf("subscribe result lost ledger event fields: %+v", state)
	}
	ctx := testledger.Context(t)
	subscribe := func(filter SubscriptionFilter) *Subscription {
		t.Helper()
		s, err := c.Subscribe(ctx, filter)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	unsubscribe := func(s *Subscription) {
		t.Helper()
		if err := s.Unsubscribe(ctx); err != nil {
			t.Fatal(err)
		}
	}

	ledger := subscribe(SubscriptionFilter{Streams: []string{StreamLedger}})
	slow := subscribe(SubscriptionFilter{Streams: []string{StreamTransactions, StreamTransactions}})
	if request := testledger.NextRequest(t, fixture, "subscribe"); !reflect.DeepEqual(request.Streams, []string{"transactions"}) {
		t.Fatalf("streams: %v", request.Streams)
	}
	second := subscribe(SubscriptionFilter{Streams: []string{StreamTransactions}, Accounts: []string{account}})
	if request := testledger.NextRequest(t, fixture, "subscribe"); len(request.Streams) != 0 || !reflect.DeepEqual(request.Accounts, []string{account}) {
		t.Fatalf("unexpected subscription: %#v", request)
	}
	watched := subscribe(SubscriptionFilter{Accounts: []string{account}})
	unrelated := subscribe(SubscriptionFilter{Accounts: []string{"rother"}})
	testledger.NextRequest(t, fixture, "subscribe")
	if err := c.Request(ctx, methods.BaseRequest{Command: "emit"}, nil); err != nil {
		t.Fatal(err)
	}
	testledger.NextRequest(t, fixture, "emit")
	receiveEvent(t, ledger, EventLedgerClosed)
	event := receiveEvent(t, second, EventTransaction)
	event.Data[0] = 'x'
	if event := receiveEvent(t, watched, EventTransaction); !json.Valid(event.Data) {
		t.Fatal("subscribers share message bytes")
	}
	if len(unrelated.Events()) != 0 || len(slow.Events()) != 1 {
		t.Fatal("unexpected event delivery")
	}
	feeRef, networkID := uint32(10), models.NetworkXRPLMainnet
	wantLedger := models.LedgerStream{
		Type: EventLedgerClosed, LedgerIndex: 15, LedgerHash: "fixture-hash", LedgerTime: 123,
		FeeBase: 10, FeeRef: &feeRef, ReserveBase: 5_000_000_000, ReserveInc: 200_000,
		TxnCount: 7, ValidatedLedgers: "1-5,10-15", NetworkID: &networkID,
	}
	state := c.LedgerState()
	if !reflect.DeepEqual(state, wantLedger) {
		t.Fatalf("ledger state = %+v, want %+v", state, wantLedger)
	}
	*state.FeeRef = 0
	*state.NetworkID = models.NetworkXahauJSHooks
	if got := c.LedgerState(); !reflect.DeepEqual(got, wantLedger) {
		t.Fatalf("ledger state changed after modifying snapshot: %+v", got)
	}

	unsubscribe(second)
	unsubscribe(slow)
	if request := testledger.NextRequest(t, fixture, "unsubscribe"); !reflect.DeepEqual(request.Streams, []string{"transactions"}) || len(request.Accounts) != 0 {
		t.Fatalf("unexpected unsubscription: %#v", request)
	}
	receiveEvent(t, slow, EventTransaction)
	if _, open := <-slow.Events(); open {
		t.Fatal("unsubscribed channel remains open")
	}
	unsubscribe(slow)
	unsubscribe(watched)
	if request := testledger.NextRequest(t, fixture, "unsubscribe"); !reflect.DeepEqual(request.Accounts, []string{account}) {
		t.Fatalf("unexpected unsubscription: %#v", request)
	}
	unsubscribe(ledger)
	if err := c.Request(ctx, methods.BaseRequest{Command: "emit"}, nil); err != nil {
		t.Fatal(err)
	}
	testledger.NextRequest(t, fixture, "emit")
	c.Disconnect()
	if c.IsConnected() {
		t.Fatal("connection remains online")
	}
	if _, open := <-unrelated.Events(); open {
		t.Fatal("subscriber channel remains open after disconnect")
	}
}

func TestConnectionRequestsAndTimeout(t *testing.T) {
	var waiting []testledger.Request
	var late testledger.Request
	fixture := testledger.New(t, 0, func(request testledger.Request, conn *websocket.Conn) bool {
		switch request.Command {
		case "echo":
			waiting = append(waiting, request)
			if len(waiting) == 2 {
				testledger.Reply(t, conn, waiting[1], waiting[1].Number)
				testledger.Reply(t, conn, waiting[0], waiting[0].Number)
			}
		case "late":
			late = request
		case "flush":
			testledger.Reply(t, conn, late, "late result")
			testledger.Reply(t, conn, request, "correct result")
		case "no_result":
			testledger.WriteJSON(t, conn, map[string]any{"id": request.ID, "type": "response", "status": "success"})
		case "null_result":
			testledger.Reply(t, conn, request, nil)
		default:
			return false
		}
		return true
	})
	c := startConnection(t, fixture, ConnectionOptions{RequestTimeout: 300 * time.Millisecond})
	ctx := testledger.Context(t)
	results := make(chan error, 2)
	for _, number := range []int{10, 20} {
		go func() {
			var response struct {
				Result int `json:"result"`
			}
			request := methods.BaseRequest{Command: "echo", Params: map[string]any{"number": number}}
			err := c.Request(ctx, request, &response)
			if err == nil && response.Result != number {
				err = errors.New("response delivered to the wrong request")
			}
			results <- err
		}()
	}
	for range 2 {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	first, second := testledger.NextRequest(t, fixture, "echo"), testledger.NextRequest(t, fixture, "echo")
	if first.ID == second.ID {
		t.Fatal("concurrent requests used the same ID")
	}
	if err := c.Request(ctx, methods.BaseRequest{Command: "late"}, nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected request deadline, got %v", err)
	}
	testledger.NextRequest(t, fixture, "late")
	var response struct {
		Status string `json:"status"`
		Result string `json:"result"`
	}
	if err := c.Request(ctx, methods.BaseRequest{Command: "flush"}, &response); err != nil || response.Status != "success" || response.Result != "correct result" {
		t.Fatalf("request after timeout: %+v, %v", response, err)
	}
	testledger.NextRequest(t, fixture, "flush")
	var envelope models.BaseResponse
	if err := c.Request(ctx, methods.BaseRequest{Command: "no_result"}, &envelope); !errors.Is(err, ErrMissingResult) {
		t.Fatalf("expected missing result error, got %v", err)
	}
	testledger.NextRequest(t, fixture, "no_result")
	if err := c.Request(ctx, methods.BaseRequest{Command: "null_result"}, &envelope); err != nil || string(envelope.Result) != "null" {
		t.Fatalf("expected a null result, got %s, %v", envelope.Result, err)
	}
	testledger.NextRequest(t, fixture, "null_result")
	session := c.activeSession()
	session.mu.Lock()
	defer session.mu.Unlock()
	if len(session.pending) != 0 {
		t.Fatalf("%d requests still pending", len(session.pending))
	}
}

func TestConnectionRequestAPIVersion(t *testing.T) {
	fixture := testledger.New(t, 0, func(request testledger.Request, conn *websocket.Conn) bool {
		if request.Command != "echo_api_version" {
			return false
		}
		testledger.Reply(t, conn, request, request.APIVersion)
		return true
	})
	for _, tt := range []struct {
		name       string
		configured int
		fallback   int
		override   int
	}{
		{"default version", 0, 1, 2},
		{"configured version", 2, 2, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			connection, err := NewConnection(Endpoint{URL: fixture.URL}, ConnectionOptions{APIVersion: tt.configured})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(connection.Disconnect)
			ctx := testledger.Context(t)
			if err := connection.Connect(ctx); err != nil {
				t.Fatal(err)
			}
			for _, version := range []struct{ requested, want int }{
				{0, tt.fallback},
				{tt.override, tt.override},
				{0, tt.fallback},
			} {
				var response struct {
					Result int `json:"result"`
				}
				request := methods.BaseRequest{Command: "echo_api_version", APIVersion: version.requested}
				if err := connection.Request(ctx, request, &response); err != nil {
					t.Fatal(err)
				}
				if response.Result != version.want {
					t.Fatalf("request APIVersion %d sent version %d, want %d", version.requested, response.Result, version.want)
				}
			}
		})
	}
}

func TestConnectionRateLimitAndReconnect(t *testing.T) {
	fixture := testledger.New(t, 21337, func(request testledger.Request, conn *websocket.Conn) bool {
		switch request.Command {
		case "tooMany":
			testledger.WriteJSON(t, conn, map[string]any{"type": "response", "id": request.ID, "status": "error", "error": "slowDown"})
		case "emit":
			testledger.WriteJSON(t, conn, map[string]any{"type": "transaction", "validated": true})
			testledger.Reply(t, conn, request, nil)
		default:
			return false
		}
		return true
	})
	backoff := 150 * time.Millisecond
	c := startConnection(t, fixture, ConnectionOptions{ReconnectDelay: time.Millisecond, RateLimitBackoff: backoff})
	ctx := testledger.Context(t)
	subscription, err := c.Subscribe(ctx, SubscriptionFilter{Streams: []string{StreamTransactions}})
	if err != nil {
		t.Fatal(err)
	}
	testledger.NextRequest(t, fixture, "subscribe")
	start := time.Now()
	if err := c.Request(ctx, methods.BaseRequest{Command: "tooMany"}, nil); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("expected rate limit error, got %v", err)
	}
	limited := testledger.NextRequest(t, fixture, "tooMany")
	reconnect := testledger.NextRequest(t, fixture, "server_info")
	if reconnect.ID <= limited.ID || time.Since(start) < backoff {
		t.Fatal("reconnect reused request IDs or skipped the backoff")
	}
	restored := testledger.NextRequest(t, fixture, "subscribe")
	if !reflect.DeepEqual(restored.Streams, []string{"ledger", "transactions"}) || fixture.Dials.Load() != 2 {
		t.Fatalf("unexpected restored subscription: %#v", restored)
	}
	for !c.IsConnected() {
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(time.Millisecond):
		}
	}
	if err := c.Request(ctx, methods.BaseRequest{Command: "emit"}, nil); err != nil {
		t.Fatal(err)
	}
	receiveEvent(t, subscription, EventTransaction)
}

func TestConnectionLocalRateLimit(t *testing.T) {
	fixture := testledger.New(t, 0, nil)
	c := startConnection(t, fixture, ConnectionOptions{RequestsPerSecond: 0.1, Burst: 2})
	ctx, cancel := context.WithTimeout(testledger.Context(t), 50*time.Millisecond)
	defer cancel()
	_, err := c.Subscribe(ctx, SubscriptionFilter{Streams: []string{StreamTransactions}})
	if !errors.Is(err, ErrRateLimited) {
		t.Fatalf("expected local rate limit, got %v", err)
	}
	if !c.IsConnected() {
		t.Fatal("local rate limit closed the socket")
	}
	select {
	case request := <-fixture.Requests:
		t.Fatalf("throttled request reached the server: %#v", request)
	default:
	}
}
