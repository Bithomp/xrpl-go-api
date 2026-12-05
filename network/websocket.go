package network

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

const ledgerCloseTimeout = 45 * time.Second

type socketSession struct {
	conn        *websocket.Conn
	logger      *slog.Logger
	done        chan struct{}
	writeGate   chan struct{}
	closed      atomic.Bool
	rateLimited atomic.Bool

	subscriptionLogs chan subscriptionLog

	mu      sync.Mutex
	pending map[uint64]chan wireMessage
}

type wireMessage struct {
	ID           uint64         `json:"id"`
	Type         string         `json:"type"`
	Status       string         `json:"status"`
	HasResult    resultPresence `json:"result"`
	Error        string         `json:"error"`
	ErrorMessage string         `json:"error_message"`
	raw          []byte
}

// resultPresence checks for a result without copying its JSON on the reader goroutine.
type resultPresence bool

func (p *resultPresence) UnmarshalJSON([]byte) error {
	*p = true
	return nil
}

func (m *wireMessage) isError() bool { return m.Error != "" || m.Status == "error" }

func newSocketSession(ws *websocket.Conn, logger *slog.Logger) *socketSession {
	return &socketSession{
		conn: ws, logger: logger, done: make(chan struct{}), writeGate: make(chan struct{}, 1),
		pending: make(map[uint64]chan wireMessage),
	}
}

func (s *socketSession) active() bool { return !s.closed.Load() && !s.rateLimited.Load() }

func (s *socketSession) close(ctx context.Context) bool {
	if !s.closed.CompareAndSwap(false, true) {
		return false
	}
	if err := s.conn.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
		logWebSocketError(ctx, s.logger, "WebSocket close failed", err)
	}
	return true
}

func (s *socketSession) disconnectError() error {
	if s.rateLimited.Load() {
		return ErrRateLimited
	}
	return ErrDisconnected
}

func logWebSocketError(ctx context.Context, logger *slog.Logger, message string, err error) {
	if logger != nil {
		logger.LogAttrs(ctx, slog.LevelWarn, message, slog.String("error", websocketErrorMessage(err)))
	}
}

func websocketErrorMessage(err error) string {
	var closeErr *websocket.CloseError
	var responseErr *ResponseError
	var urlErr *url.Error
	switch {
	case errors.As(err, &closeErr):
		return (&websocket.CloseError{Code: closeErr.Code}).Error()
	case errors.As(err, &responseErr):
		if errors.Is(responseErr, ErrRateLimited) {
			return ErrRateLimited.Error()
		}
		if code, err := strconv.ParseInt(responseErr.Response.ErrorCode, 10, 64); err == nil && code != 0 {
			return fmt.Sprintf("server returned RPC error %d", code)
		}
		return "server returned an RPC error"
	case errors.As(err, &urlErr):
		return websocketErrorMessage(urlErr.Err)
	default:
		return err.Error()
	}
}

func (s *socketSession) refreshReadDeadline(ctx context.Context) bool {
	err := s.conn.SetReadDeadline(time.Now().Add(ledgerCloseTimeout))
	if err == nil {
		return true
	}
	if s.close(ctx) && ctx.Err() == nil {
		logWebSocketError(ctx, s.logger, "WebSocket could not set read deadline", err)
	}
	return false
}

func (s *socketSession) read(ctx context.Context, onEvent func(string, json.RawMessage)) {
	defer close(s.done)

	s.conn.SetReadLimit(16 << 20)
	if !s.refreshReadDeadline(ctx) {
		return
	}
	for {
		_, data, err := s.conn.ReadMessage()
		if err != nil {
			var closeError *websocket.CloseError
			if errors.As(err, &closeError) && (closeError.Code == websocket.CloseTryAgainLater ||
				strings.Contains(strings.ToLower(closeError.Text), "load") ||
				strings.Contains(strings.ToLower(closeError.Text), "rate limit")) {
				s.rateLimited.Store(true)
			}
			if s.close(ctx) && ctx.Err() == nil && s.logger != nil {
				var timeout net.Error
				switch {
				case s.rateLimited.Load():
					logWebSocketError(ctx, s.logger, "WebSocket rate limited", err)
				case errors.As(err, &timeout) && timeout.Timeout():
					s.logger.WarnContext(ctx, "WebSocket timed out waiting for ledgerClosed")
				default:
					logWebSocketError(ctx, s.logger, "WebSocket read failed", err)
				}
			}
			return
		}
		var message wireMessage
		if err := json.Unmarshal(data, &message); err != nil {
			continue
		}
		limited := isRateLimitResponse(message.Error, message.ErrorMessage)
		if limited {
			s.rateLimited.Store(true)
		}
		if message.ID != 0 {
			s.mu.Lock()
			reply := s.pending[message.ID]
			delete(s.pending, message.ID)
			s.mu.Unlock()
			if reply != nil {
				message.raw = data
				reply <- message
			}
		}
		if limited {
			s.close(ctx)
			if ctx.Err() == nil && s.logger != nil {
				s.logger.WarnContext(ctx, "WebSocket rate limited")
			}
			return
		}
		if message.ID != 0 {
			continue
		}
		if message.Type == EventLedgerClosed && !s.refreshReadDeadline(ctx) {
			return
		}
		if message.Type != "" && message.Type != "response" {
			onEvent(message.Type, data)
		}
	}
}

func (s *socketSession) request(ctx context.Context, id uint64, payload []byte) (wireMessage, error) {
	var empty wireMessage
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	select {
	case <-ctx.Done():
		return empty, ctx.Err()
	case <-s.done:
		return empty, s.disconnectError()
	case s.writeGate <- struct{}{}:
	}
	if err := ctx.Err(); err != nil {
		<-s.writeGate
		return empty, err
	}
	if !s.active() {
		<-s.writeGate
		return empty, s.disconnectError()
	}
	reply := make(chan wireMessage, 1)
	s.mu.Lock()
	s.pending[id] = reply
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.pending, id)
		s.mu.Unlock()
	}()

	deadline, _ := ctx.Deadline()
	err := s.conn.SetWriteDeadline(deadline)
	if err == nil {
		err = s.conn.WriteMessage(websocket.TextMessage, payload)
	} else {
		err = fmt.Errorf("set write deadline: %w", err)
	}
	if err != nil {
		closed := s.close(ctx)
		<-s.writeGate
		if closed {
			logWebSocketError(ctx, s.logger, "WebSocket write failed", err)
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return empty, ctxErr
		}
		return empty, s.disconnectError()
	}
	<-s.writeGate

	select {
	case response := <-reply:
		return response, nil
	case <-ctx.Done():
		return empty, ctx.Err()
	case <-s.done:
		select {
		case response := <-reply:
			return response, nil
		default:
			return empty, s.disconnectError()
		}
	}
}
