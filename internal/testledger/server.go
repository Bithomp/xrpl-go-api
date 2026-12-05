// Package testledger provides a local WebSocket ledger fixture for tests.
package testledger

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Bithomp/xrpl-go-api/models"
	"github.com/gorilla/websocket"
)

type Request struct {
	ID          uint64          `json:"id"`
	Command     string          `json:"command"`
	APIVersion  int             `json:"api_version"`
	Streams     []string        `json:"streams"`
	Accounts    []string        `json:"accounts"`
	Account     string          `json:"account"`
	LedgerIndex json.RawMessage `json:"ledger_index"`
	LedgerHash  string          `json:"ledger_hash"`
	SignerLists bool            `json:"signer_lists"`
	Queue       bool            `json:"queue"`
	Number      int             `json:"number"`
}

type Server struct {
	URL      string
	Requests chan Request
	Dials    atomic.Int32
}

func New(t *testing.T, network models.NetworkID, handle func(Request, *websocket.Conn) bool) *Server {
	t.Helper()
	fixture := &Server{Requests: make(chan Request, 256)}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upgrader := websocket.Upgrader{}
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer Close(t, conn)
		fixture.Dials.Add(1)
		for {
			var request Request
			if err := conn.ReadJSON(&request); err != nil {
				return
			}
			fixture.Requests <- request
			if handle != nil && handle(request, conn) {
				continue
			}
			switch request.Command {
			case "server_info":
				Reply(t, conn, request, map[string]any{"info": map[string]any{
					"network_id": network, "build_version": "fixture", "complete_ledgers": "1-10",
				}})
			case "subscribe":
				Reply(t, conn, request, map[string]any{"ledger_index": 10, "network_id": network})
			default:
				Reply(t, conn, request, map[string]any{})
			}
		}
	}))
	fixture.URL = "ws" + strings.TrimPrefix(server.URL, "http")
	t.Cleanup(server.Close)
	return fixture
}

func Close(t testing.TB, conn *websocket.Conn) {
	t.Helper()
	if err := conn.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
		t.Errorf("close fixture WebSocket: %v", err)
	}
}

func WriteJSON(t testing.TB, conn *websocket.Conn, value any) {
	t.Helper()
	if err := conn.WriteJSON(value); err != nil {
		t.Errorf("write fixture WebSocket message: %v", err)
		Close(t, conn)
	}
}

func Reply(t testing.TB, conn *websocket.Conn, request Request, result any) {
	t.Helper()
	WriteJSON(t, conn, map[string]any{"type": "response", "id": request.ID, "status": "success", "result": result})
}

func NextRequest(t *testing.T, fixture *Server, command string) Request {
	t.Helper()
	select {
	case request := <-fixture.Requests:
		if request.Command != command || request.ID == 0 || request.APIVersion != 1 {
			t.Fatalf("unexpected request %#v, wanted %s and API version 1", request, command)
		}
		return request
	case <-time.After(2 * time.Second):
		t.Fatalf("no %s request", command)
		return Request{}
	}
}

func Context(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	return ctx
}
