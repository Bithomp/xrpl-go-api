package network

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/Bithomp/xrpl-go-api/internal/testledger"
	"github.com/gorilla/websocket"
)

type readDeadlineFailingConn struct {
	net.Conn
	failOn int
	calls  int
}

func (c *readDeadlineFailingConn) SetReadDeadline(deadline time.Time) error {
	c.calls++
	if c.calls == c.failOn {
		return errors.New("fixture read deadline failure")
	}
	return c.Conn.SetReadDeadline(deadline)
}

func TestSocketSessionReadDeadlineFailure(t *testing.T) {
	for _, test := range []struct {
		name   string
		failOn int
	}{
		{"initial", 1},
		{"ledgerClosed refresh", 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := testledger.New(t, 0, func(_ testledger.Request, conn *websocket.Conn) bool {
				testledger.WriteJSON(t, conn, map[string]string{"type": EventLedgerClosed})
				return true
			})
			ctx := testledger.Context(t)
			var conn *readDeadlineFailingConn
			session := dialTestSocketSession(t, ctx, fixture.URL, func(raw net.Conn) net.Conn {
				conn = &readDeadlineFailingConn{Conn: raw, failOn: test.failOn}
				return conn
			})
			go session.read(ctx, func(string, json.RawMessage) {})

			if test.failOn == 2 {
				_, err := session.request(ctx, 1, []byte(`{"id":1,"command":"emit"}`))
				if !errors.Is(err, ErrDisconnected) {
					t.Fatalf("pending request returned %v, want %v", err, ErrDisconnected)
				}
			}
			select {
			case <-session.done:
			case <-ctx.Done():
				t.Fatal("reader did not stop after the deadline failure")
			}
			if session.active() || conn.calls != test.failOn {
				t.Fatalf("session active = %v, deadline attempts = %d, want false and %d", session.active(), conn.calls, test.failOn)
			}
		})
	}
}

type writeFailingConn struct {
	net.Conn
	failWrites bool
}

func (c *writeFailingConn) Write(data []byte) (int, error) {
	if c.failWrites {
		return 0, errors.New("fixture WebSocket write failure")
	}
	return c.Conn.Write(data)
}

func TestSocketSessionWriteFailure(t *testing.T) {
	fixture := testledger.New(t, 0, nil)
	ctx := testledger.Context(t)
	var conn *writeFailingConn
	session := dialTestSocketSession(t, ctx, fixture.URL, func(raw net.Conn) net.Conn {
		conn = &writeFailingConn{Conn: raw}
		return conn
	})
	conn.failWrites = true
	go session.read(ctx, func(string, json.RawMessage) {})

	results := make(chan error, 2)
	for _, id := range []uint64{1, 2} {
		go func() {
			_, err := session.request(ctx, id, []byte(`{"command":"echo"}`))
			results <- err
		}()
	}
	for range 2 {
		if err := <-results; !errors.Is(err, ErrDisconnected) {
			t.Fatalf("request returned %v, want %v", err, ErrDisconnected)
		}
	}
	select {
	case <-session.done:
	case <-ctx.Done():
		t.Fatal("reader did not stop after the write failure")
	}
	if session.active() || len(session.writeGate) != 0 || len(session.pending) != 0 {
		t.Fatal("write failure left the session active or requests pending")
	}
}

func dialTestSocketSession(t *testing.T, ctx context.Context, url string, wrap func(net.Conn) net.Conn) *socketSession {
	t.Helper()
	dialer := websocket.Dialer{NetDialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		var tcp net.Dialer
		conn, err := tcp.DialContext(ctx, network, addr)
		if err != nil {
			return nil, err
		}
		return wrap(conn), nil
	}}
	ws, _, err := dialer.DialContext(ctx, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	session := newSocketSession(ws, nil)
	t.Cleanup(func() { session.close(ctx) })
	return session
}
