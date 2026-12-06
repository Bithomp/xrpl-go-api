package network

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bithomp/xrpl-go-api/internal/testledger"
	"github.com/Bithomp/xrpl-go-api/methods"
	"github.com/gorilla/websocket"
)

func TestConnectionLogLevels(t *testing.T) {
	const closedLedgerIndex = 12
	const apiV1Hash = "fixture-api-v1-hash"
	const apiV2Hash = "fixture-api-v2-hash"
	for _, level := range []slog.Level{slog.LevelDebug, slog.LevelInfo, slog.LevelWarn} {
		t.Run(level.String(), func(t *testing.T) {
			fixture := testledger.New(t, 0, func(request testledger.Request, conn *websocket.Conn) bool {
				switch request.Command {
				case "emit":
					testledger.WriteJSON(t, conn, map[string]any{
						"type": "ledgerClosed", "ledger_index": closedLedgerIndex, "fixture": "fixture-event-value",
					})
					testledger.WriteJSON(t, conn, map[string]any{
						"type": "transaction", "validated": true, "ledger_index": closedLedgerIndex,
						"transaction": map[string]any{"hash": apiV1Hash},
					})
					testledger.WriteJSON(t, conn, map[string]any{
						"type": "transaction", "validated": true, "ledger_index": closedLedgerIndex,
						"hash": apiV2Hash, "tx_json": map[string]any{"TransactionType": "Payment"},
					})
					testledger.Reply(t, conn, request, nil)
				case "rate_limit":
					testledger.WriteJSON(t, conn, map[string]any{
						"id": request.ID, "type": "response", "status": "error",
						"error": "slowDown", "error_message": "fixture-rpc-message",
					})
				default:
					return false
				}
				return true
			})
			var output bytes.Buffer
			eventLogged := make(chan struct{}, 3)
			releaseEventLog := make(chan struct{})
			logger := slog.New(slog.NewJSONHandler(&output, &slog.HandlerOptions{
				Level: level,
				ReplaceAttr: func(_ []string, attr slog.Attr) slog.Attr {
					if attr.Key == "event" {
						eventLogged <- struct{}{}
						<-releaseEventLog
					}
					return attr
				},
			}))
			client, err := NewClient([]Endpoint{{URL: fixture.URL + "/fixture-url-path?token=fixture-url-token"}}, ClientOptions{
				ConnectionOptions: ConnectionOptions{Logger: logger, RateLimitBackoff: time.Millisecond},
			})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(client.Disconnect)
			ctx := testledger.Context(t)
			if err := client.Connect(ctx); err != nil {
				t.Fatal(err)
			}
			testledger.NextRequest(t, fixture, "server_info")
			testledger.NextRequest(t, fixture, "subscribe")
			connection := client.Connections()[0]
			subscription, err := connection.Subscribe(ctx, SubscriptionFilter{Streams: []string{StreamLedger, StreamTransactions}})
			if err != nil {
				t.Fatal(err)
			}
			testledger.NextRequest(t, fixture, "subscribe")
			err = connection.Request(ctx, methods.BaseRequest{Command: "emit"}, nil)
			close(releaseEventLog)
			if err != nil {
				t.Fatalf("request could not complete while logging a subscription event: %v", err)
			}
			testledger.NextRequest(t, fixture, "emit")
			receiveEvent(t, subscription, EventLedgerClosed)
			receiveEvent(t, subscription, EventTransaction)
			receiveEvent(t, subscription, EventTransaction)
			if level == slog.LevelDebug {
				for range 3 {
					select {
					case <-eventLogged:
					case <-ctx.Done():
						t.Fatal("subscription event was not logged")
					}
				}
			}

			request := methods.BaseRequest{Command: "rate_limit", Params: map[string]any{"fixture": "fixture-request-value"}}
			if err := connection.Request(ctx, request, nil); !errors.Is(err, ErrRateLimited) {
				t.Fatalf("expected rate limiting, got %v", err)
			}
			testledger.NextRequest(t, fixture, "rate_limit")
			testledger.NextRequest(t, fixture, "server_info")
			client.Disconnect()

			logs := output.String()
			levels := make(map[string]bool)
			transactionHashes := make(map[string]bool)
			var sawReconnectScheduled, sawLedgerClose bool
			var rateLimitWarnings int
			for line := range strings.SplitSeq(strings.TrimSpace(logs), "\n") {
				var record struct {
					Level       string          `json:"level"`
					Message     string          `json:"msg"`
					URL         string          `json:"url"`
					Event       string          `json:"event"`
					LedgerIndex uint32          `json:"ledger_index"`
					TxHash      string          `json:"tx_hash"`
					RetryIn     time.Duration   `json:"retry_in"`
					RateLimited json.RawMessage `json:"rate_limited"`
					Error       string          `json:"error"`
				}
				if err := json.Unmarshal([]byte(line), &record); err != nil {
					t.Fatalf("invalid JSON log record %q: %v", line, err)
				}
				if record.URL != fixture.URL {
					t.Errorf("log URL = %q, want %q", record.URL, fixture.URL)
				}
				levels[record.Level] = true
				if record.Message == "WebSocket reconnect scheduled" {
					sawReconnectScheduled = true
					if record.Level != "INFO" || record.RetryIn != time.Millisecond || record.RateLimited != nil {
						t.Errorf("unexpected reconnect scheduling log: %s", line)
					}
				}
				if record.Message == "WebSocket rate limited" {
					rateLimitWarnings++
					if record.Level != "WARN" || record.Error != "" {
						t.Errorf("unexpected rate-limit warning: %s", line)
					}
				}
				switch record.Event {
				case EventLedgerClosed:
					sawLedgerClose = true
					if record.LedgerIndex != closedLedgerIndex {
						t.Errorf("logged ledger index = %d, want %d", record.LedgerIndex, closedLedgerIndex)
					}
				case EventTransaction:
					transactionHashes[record.TxHash] = true
					if record.Level != "DEBUG" || record.LedgerIndex != closedLedgerIndex {
						t.Errorf("unexpected transaction log record: %s", line)
					}
				}
			}
			if sawReconnectScheduled != (level <= slog.LevelInfo) {
				t.Errorf("unexpected reconnect scheduling log visibility in %q", logs)
			}
			if rateLimitWarnings != 1 {
				t.Errorf("expected one rate-limit warning in %q", logs)
			}
			if levels["INFO"] != (level <= slog.LevelInfo) {
				t.Errorf("unexpected info visibility in %q", logs)
			}
			if levels["DEBUG"] != (level <= slog.LevelDebug) {
				t.Errorf("unexpected debug visibility in %q", logs)
			}
			if sawLedgerClose != (level == slog.LevelDebug) {
				t.Errorf("unexpected subscription event visibility in %q", logs)
			}
			if level == slog.LevelDebug {
				if len(transactionHashes) != 2 || !transactionHashes[apiV1Hash] || !transactionHashes[apiV2Hash] {
					t.Errorf("unexpected logged transaction hashes: %v", transactionHashes)
				}
			} else if len(transactionHashes) != 0 {
				t.Errorf("unexpected transaction logs at %s: %v", level, transactionHashes)
			}
			for _, value := range []string{"fixture-url-path", "fixture-url-token", "fixture-request-value", "fixture-rpc-message", "fixture-event-value"} {
				if strings.Contains(logs, value) {
					t.Errorf("unexpected request or endpoint data in %q", logs)
				}
			}
		})
	}
}

func TestConnectionLogsDroppedSubscriptionEvents(t *testing.T) {
	fixture := testledger.New(t, 0, func(request testledger.Request, conn *websocket.Conn) bool {
		if request.Command != "emit" {
			return false
		}
		for _, index := range []int{11, 12} {
			testledger.WriteJSON(t, conn, map[string]any{"type": EventLedgerClosed, "ledger_index": index})
		}
		testledger.Reply(t, conn, request, nil)
		return true
	})

	const dropMessage = "WebSocket subscription event dropped"
	var output bytes.Buffer
	warningStarted := make(chan struct{}, 1)
	releaseWarning := make(chan struct{})
	logger := slog.New(slog.NewJSONHandler(&output, &slog.HandlerOptions{
		Level: slog.LevelWarn,
		ReplaceAttr: func(_ []string, attr slog.Attr) slog.Attr {
			if attr.Key == slog.MessageKey && attr.Value.String() == dropMessage {
				select {
				case warningStarted <- struct{}{}:
				default:
				}
				<-releaseWarning
			}
			return attr
		},
	}))
	connection := startConnection(t, fixture, ConnectionOptions{Logger: logger, SubscriptionBuffer: 1})
	ctx := testledger.Context(t)
	for range 2 {
		if _, err := connection.Subscribe(ctx, SubscriptionFilter{Streams: []string{StreamLedger}}); err != nil {
			t.Fatal(err)
		}
	}
	err := connection.Request(ctx, methods.BaseRequest{Command: "emit"}, nil)
	close(releaseWarning)
	if err != nil {
		t.Fatalf("request could not complete while logging the drop: %v", err)
	}
	select {
	case <-warningStarted:
	case <-ctx.Done():
		t.Fatal("subscription drop warning was not logged")
	}
	connection.Disconnect()

	var record struct {
		Level              string `json:"level"`
		Message            string `json:"msg"`
		Event              string `json:"event"`
		LedgerIndex        uint32 `json:"ledger_index"`
		DroppedSubscribers int    `json:"dropped_subscribers"`
	}
	if err := json.Unmarshal(output.Bytes(), &record); err != nil {
		t.Fatalf("expected one warning, got %q: %v", output.String(), err)
	}
	if record.Level != "WARN" || record.Message != dropMessage || record.Event != EventLedgerClosed ||
		record.LedgerIndex != 12 || record.DroppedSubscribers != 2 {
		t.Fatalf("unexpected subscription drop warning: %+v", record)
	}
}

func TestConnectionLogsReconnectCause(t *testing.T) {
	const closeText = "fixture-close-text"
	const closeError = "websocket: close 1001 (going away)"
	fixture := testledger.New(t, 0, func(request testledger.Request, conn *websocket.Conn) bool {
		if request.Command != "close" {
			return false
		}
		if err := conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseGoingAway, closeText), time.Now().Add(time.Second)); err != nil {
			t.Errorf("write fixture WebSocket close frame: %v", err)
			testledger.Close(t, conn)
		}
		return true
	})
	var output bytes.Buffer
	reconnected := make(chan struct{}, 1)
	logger := slog.New(slog.NewJSONHandler(&output, &slog.HandlerOptions{
		Level: slog.LevelWarn,
		ReplaceAttr: func(_ []string, attr slog.Attr) slog.Attr {
			if attr.Key == slog.MessageKey && attr.Value.String() == "WebSocket reconnected" {
				reconnected <- struct{}{}
			}
			return attr
		},
	}))
	connection := startConnection(t, fixture, ConnectionOptions{Logger: logger, ReconnectDelay: time.Millisecond})
	ctx := testledger.Context(t)
	if err := connection.Request(ctx, methods.BaseRequest{Command: "close"}, nil); !errors.Is(err, ErrDisconnected) {
		t.Fatalf("expected the request to disconnect, got %v", err)
	}
	select {
	case <-reconnected:
	case <-ctx.Done():
		t.Fatal("reconnection was not logged")
	}
	connection.Disconnect()
	logs := output.String()
	if strings.Contains(logs, closeText) {
		t.Fatalf("server close text leaked into the logs: %s", logs)
	}
	var messages []string
	for line := range strings.SplitSeq(strings.TrimSpace(logs), "\n") {
		var record struct {
			Level   string `json:"level"`
			Message string `json:"msg"`
			Error   string `json:"error"`
		}
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatal(err)
		}
		if record.Level != "WARN" {
			t.Fatalf("unexpected reconnect log: %s", line)
		}
		if record.Message == "WebSocket read failed" && record.Error != closeError {
			t.Fatalf("unexpected WebSocket read error: %q", record.Error)
		}
		messages = append(messages, record.Message)
	}
	want := []string{"WebSocket read failed", "WebSocket reconnected"}
	if !slices.Equal(messages, want) {
		t.Fatalf("unexpected reconnect messages: %v", messages)
	}
}
