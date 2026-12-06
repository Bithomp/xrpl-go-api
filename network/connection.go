package network

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Bithomp/xrpl-go-api/methods"
	"github.com/Bithomp/xrpl-go-api/models"
	"github.com/gorilla/websocket"
	"golang.org/x/time/rate"
)

const (
	defaultRequestTimeout     = 15 * time.Second
	defaultConnectTimeout     = 5 * time.Second
	defaultReconnectDelay     = 5 * time.Second
	defaultRateLimitBackoff   = 75 * time.Second
	defaultRateLimitBurst     = 1
	defaultSubscriptionBuffer = 32
	defaultAPIVersion         = 1

	subscriptionGateCapacity = 1 // Allow one subscription change at a time.
	subscriptionLogBuffer    = 32
)

var (
	ErrDisconnected           = errors.New("no connected endpoint")
	ErrRateLimited            = errors.New("endpoint rate limited")
	ErrInvalidEndpoint        = errors.New("endpoint must be a ws:// or wss:// URL")
	ErrCommandRequired        = errors.New("command is required")
	ErrUseSubscriptionMethods = errors.New("use Subscribe and Subscription.Unsubscribe")
	ErrMissingResult          = errors.New("response has no result")
	errRequestThrottled       = fmt.Errorf("%w: request exceeds the configured rate within its deadline", ErrRateLimited)
)

// Endpoint identifies a WebSocket server. A configured network ID is checked
// against the ID reported by the server when available.
type Endpoint struct {
	URL            string
	Type           string // Optional comma-separated tags, such as "history".
	NetworkID      *models.NetworkID
	RequestTimeout time.Duration
	ConnectTimeout time.Duration
}

type ConnectionOptions struct {
	RequestTimeout     time.Duration // Default 15 seconds.
	ConnectTimeout     time.Duration // Default 5 seconds.
	ReconnectDelay     time.Duration // Default 5 seconds.
	RateLimitBackoff   time.Duration // Default 75 seconds.
	RequestsPerSecond  float64       // Zero uses only server-directed rate limiting.
	Burst              int           // Default 1 when RequestsPerSecond is set.
	SubscriptionBuffer int           // Default 32 events per subscriber.
	APIVersion         int           // Default 1, compatible with rippled and xahaud.
	Logger             *slog.Logger  // Optional logger for connection, request, and subscription events.
}

// ResponseError makes a ledger error response available as a Go error.
type ResponseError struct {
	Response methods.ErrorResponse
}

func (e *ResponseError) Error() string {
	if e.Response.ErrorMessage == "" {
		return e.Response.Error
	}
	return e.Response.Error + ": " + e.Response.ErrorMessage
}

func (e *ResponseError) Is(target error) bool {
	return target == ErrRateLimited && isRateLimitResponse(e.Response.Error, e.Response.ErrorMessage)
}

func isRateLimitResponse(name, message string) bool {
	name = strings.ToLower(name)
	return name == "slowdown" || name == "toobusy" ||
		name == "ratelimited" || strings.HasPrefix(name, "rate limit") ||
		strings.Contains(strings.ToLower(message), "too much load")
}

// Connection manages one endpoint and restores its subscriptions after a reconnect.
type Connection struct {
	endpoint        Endpoint
	configuredTypes []string
	options         ConnectionOptions
	limiter         *rate.Limiter
	nextID          atomic.Uint64

	lifecycle sync.Mutex
	mu        sync.RWMutex
	run       *connectionRun
	session   *socketSession
	info      methods.ServerInfo
	types     []string
	ledger    models.LedgerStream
	latency   time.Duration
	online    time.Time

	subscriptionGate chan struct{}
	subscribers      map[subscriptionKey]map[*Subscription]struct{}
}

type connectionRun struct {
	cancel context.CancelFunc
	done   chan struct{}
	first  chan struct{}
	err    error
}

type subscriptionLog struct {
	kind               string
	size               int
	details            []slog.Attr
	droppedSubscribers int
}

func NewConnection(endpoint Endpoint, options ConnectionOptions) (*Connection, error) {
	parsed, err := url.Parse(endpoint.URL)
	if err != nil || parsed.Hostname() == "" || (parsed.Scheme != "ws" && parsed.Scheme != "wss") || parsed.Fragment != "" {
		return nil, ErrInvalidEndpoint
	}
	if endpoint.RequestTimeout > 0 {
		options.RequestTimeout = endpoint.RequestTimeout
	}
	if endpoint.ConnectTimeout > 0 {
		options.ConnectTimeout = endpoint.ConnectTimeout
	}
	if options.RequestTimeout <= 0 {
		options.RequestTimeout = defaultRequestTimeout
	}
	if options.ConnectTimeout <= 0 {
		options.ConnectTimeout = defaultConnectTimeout
	}
	if options.ReconnectDelay <= 0 {
		options.ReconnectDelay = defaultReconnectDelay
	}
	if options.RateLimitBackoff <= 0 {
		options.RateLimitBackoff = defaultRateLimitBackoff
	}
	if options.Burst <= 0 {
		options.Burst = defaultRateLimitBurst
	}
	if options.SubscriptionBuffer <= 0 {
		options.SubscriptionBuffer = defaultSubscriptionBuffer
	}
	if options.APIVersion <= 0 {
		options.APIVersion = defaultAPIVersion
	}
	if options.Logger != nil {
		options.Logger = options.Logger.With(slog.String("url", parsed.Scheme+"://"+parsed.Host))
	}
	var types []string
	for tag := range strings.SplitSeq(endpoint.Type, ",") {
		tag = strings.TrimSpace(tag)
		if tag != "" && !slices.Contains(types, tag) {
			types = append(types, tag)
		}
	}
	connection := &Connection{
		endpoint:         endpoint,
		configuredTypes:  types,
		options:          options,
		types:            types,
		subscriptionGate: make(chan struct{}, subscriptionGateCapacity),
		subscribers:      make(map[subscriptionKey]map[*Subscription]struct{}),
	}
	connection.endpoint.NetworkID = clonePointer(endpoint.NetworkID)
	if options.RequestsPerSecond > 0 {
		connection.limiter = rate.NewLimiter(rate.Limit(options.RequestsPerSecond), options.Burst)
	}
	return connection, nil
}

func clonePointer[T any](value *T) *T {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}

func (c *Connection) URL() string { return c.endpoint.URL }

// Type returns the configured comma-separated type tags.
func (c *Connection) Type() string { return c.endpoint.Type }

// Types returns a snapshot of the configured and detected endpoint tags.
func (c *Connection) Types() []string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return slices.Clone(c.types)
}

// Connect starts the connection and waits for its initial attempt. If that
// attempt fails, retries continue until Disconnect. ctx only bounds the wait.
func (c *Connection) Connect(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return c.waitForConnection(ctx, c.start())
}

func (c *Connection) start() *connectionRun {
	c.lifecycle.Lock()
	defer c.lifecycle.Unlock()
	c.mu.Lock()
	defer c.mu.Unlock()
	run := c.run
	if run == nil {
		runCtx, cancel := context.WithCancel(context.Background())
		run = &connectionRun{cancel: cancel, done: make(chan struct{}), first: make(chan struct{})}
		c.run = run
		go c.reconnect(runCtx, run)
	}
	return run
}

func (c *Connection) waitForConnection(ctx context.Context, run *connectionRun) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-run.done:
		return ErrDisconnected
	case <-run.first:
		c.mu.RLock()
		connected := c.run == run && c.session != nil && c.session.active()
		c.mu.RUnlock()
		if connected {
			return nil
		}
		if run.err != nil {
			return run.err
		}
		return ErrDisconnected
	}
}

// Disconnect stops retries and closes local subscriber channels. Connect can
// start the connection again.
func (c *Connection) Disconnect() {
	c.lifecycle.Lock()
	defer c.lifecycle.Unlock()
	c.mu.RLock()
	run := c.run
	c.mu.RUnlock()
	if run == nil {
		return
	}
	run.cancel()
	<-run.done

	c.subscriptionGate <- struct{}{}
	defer func() { <-c.subscriptionGate }()
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, subscribers := range c.subscribers {
		for subscription := range subscribers {
			c.removeSubscription(subscription)
		}
	}
	c.run = nil
}

func (c *Connection) IsConnected() bool { return c.activeSession() != nil }

func (c *Connection) activeSession() *socketSession {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.session != nil && c.session.active() {
		return c.session
	}
	return nil
}

func (c *Connection) ServerInfo() methods.ServerInfo {
	c.mu.RLock()
	info := c.info
	c.mu.RUnlock()
	return cloneServerInfo(info)
}

// LedgerState returns a snapshot of the latest validated ledger reported by the server.
func (c *Connection) LedgerState() models.LedgerStream {
	c.mu.RLock()
	defer c.mu.RUnlock()
	state := c.ledger
	state.FeeRef = clonePointer(state.FeeRef)
	state.NetworkID = clonePointer(state.NetworkID)
	return state
}

func (c *Connection) OnlineSince() time.Time {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.session == nil || !c.session.active() {
		return time.Time{}
	}
	return c.online
}

func (c *Connection) networkID() *models.NetworkID {
	if c.endpoint.NetworkID != nil {
		return c.endpoint.NetworkID
	}
	if c.info.NetworkID != nil {
		return c.info.NetworkID
	}
	return c.ledger.NetworkID
}

// Request sends a ledger request and decodes the full reply into response, which may be nil.
// Ledger rejections return a *ResponseError.
// Use Subscribe for subscriptions managed across callers and reconnects.
func (c *Connection) Request(ctx context.Context, request methods.BaseRequest, response any) error {
	switch request.Command {
	case "":
		return ErrCommandRequired
	case subscribeCommand, unsubscribeCommand:
		return ErrUseSubscriptionMethods
	}
	session := c.activeSession()
	if session == nil {
		return ErrDisconnected
	}
	return c.request(ctx, session, request, response)
}

func (c *Connection) request(ctx context.Context, session *socketSession, request methods.BaseRequest, response any) error {
	ctx, cancel := context.WithTimeout(ctx, c.options.RequestTimeout)
	defer cancel()
	if err := c.waitForRateLimit(ctx, session); err != nil {
		return err
	}
	id := c.nextID.Add(1)
	fields := make(map[string]any, len(request.Params)+3)
	maps.Copy(fields, request.Params)
	fields["id"] = id
	fields["command"] = request.Command
	apiVersion := request.APIVersion
	if apiVersion <= 0 {
		apiVersion = c.options.APIVersion
	}
	fields["api_version"] = apiVersion
	logger := c.options.Logger
	logRequest := logger != nil && logger.Enabled(ctx, slog.LevelDebug)
	var start time.Time
	if logRequest {
		start = time.Now()
	}
	err := requestResponse(ctx, session, id, request.Command, fields, response)
	if logRequest {
		logger.LogAttrs(ctx, slog.LevelDebug, "WebSocket request completed",
			slog.String("command", request.Command),
			slog.Uint64("request_id", id),
			slog.Int("api_version", apiVersion),
			slog.Duration("duration", time.Since(start)),
			slog.Bool("success", err == nil),
			slog.Bool("timed_out", errors.Is(err, context.DeadlineExceeded)),
		)
	}
	return err
}

func requestResponse(ctx context.Context, session *socketSession, id uint64, command string, fields map[string]any, response any) error {
	payload, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	reply, err := session.request(ctx, id, payload)
	if err != nil {
		return err
	}
	if reply.isError() {
		var errorResponse methods.ErrorResponse
		if err := json.Unmarshal(reply.raw, &errorResponse); err != nil {
			return fmt.Errorf("decode %s error response: %w", command, err)
		}
		if errorResponse.Error == "" {
			errorResponse.Error = "unknownError"
		}
		return &ResponseError{Response: errorResponse}
	}
	if response == nil {
		return nil
	}
	if !reply.HasResult {
		return ErrMissingResult
	}
	if err := json.Unmarshal(reply.raw, response); err != nil {
		return fmt.Errorf("decode %s response: %w", command, err)
	}
	return nil
}

func (c *Connection) waitForRateLimit(ctx context.Context, session *socketSession) error {
	if c.limiter == nil {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if !session.active() {
		return session.disconnectError()
	}
	now := time.Now()
	reservation := c.limiter.ReserveN(now, 1)
	delay := reservation.DelayFrom(now)
	deadline, _ := ctx.Deadline()
	if delay > deadline.Sub(now) {
		reservation.CancelAt(now)
		return errRequestThrottled
	}
	if delay == 0 {
		return nil
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		reservation.Cancel()
		return ctx.Err()
	case <-session.done:
		reservation.Cancel()
		return session.disconnectError()
	case <-timer.C:
		return nil
	}
}

func (c *Connection) reconnect(ctx context.Context, run *connectionRun) {
	defer close(run.done)
	first := true
	connectedBefore := false
	logger := c.options.Logger
	for ctx.Err() == nil {
		err := c.serve(ctx, func(latency time.Duration) {
			if first {
				close(run.first)
				first = false
			}
			if logger != nil {
				if connectedBefore {
					logger.LogAttrs(ctx, slog.LevelWarn, "WebSocket reconnected", slog.Duration("latency", latency))
				} else {
					logger.LogAttrs(ctx, slog.LevelInfo, "WebSocket connected", slog.Duration("latency", latency))
				}
			}
			connectedBefore = true
		})
		if first {
			run.err = err
			close(run.first)
			first = false
		}
		if ctx.Err() != nil {
			return
		}
		delay := c.options.ReconnectDelay
		if errors.Is(err, ErrRateLimited) && !errors.Is(err, errRequestThrottled) {
			delay = c.options.RateLimitBackoff
		}
		if logger != nil {
			logger.InfoContext(ctx, "WebSocket reconnect scheduled", slog.Duration("retry_in", delay))
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func (c *Connection) serve(ctx context.Context, ready func(time.Duration)) error {
	logger := c.options.Logger
	dialer := *websocket.DefaultDialer
	dialer.HandshakeTimeout = c.options.ConnectTimeout
	ws, response, err := dialer.DialContext(ctx, c.URL(), nil)
	if err != nil {
		if response != nil && response.StatusCode == http.StatusTooManyRequests {
			if logger != nil && ctx.Err() == nil {
				logger.WarnContext(ctx, "WebSocket rate limited", slog.Int("http_status", response.StatusCode))
			}
			return ErrRateLimited
		}
		if logger != nil && ctx.Err() == nil {
			attrs := []slog.Attr{slog.String("error", websocketErrorMessage(err))}
			if response != nil {
				attrs = append(attrs, slog.Int("http_status", response.StatusCode))
			}
			logger.LogAttrs(ctx, slog.LevelWarn, "WebSocket handshake failed", attrs...)
		}
		return err
	}

	session := newSocketSession(ws, logger)
	if logger != nil {
		session.subscriptionLogs = make(chan subscriptionLog, subscriptionLogBuffer)
	}
	c.mu.Lock()
	c.ledger = models.LedgerStream{}
	c.mu.Unlock()
	go session.read(ctx, func(kind string, data json.RawMessage) {
		c.handleEvent(ctx, session, kind, data)
	})
	defer func() {
		session.close(ctx)
		<-session.done
		c.mu.Lock()
		c.session = nil
		c.types = c.configuredTypes
		c.mu.Unlock()
	}()
	info, latency, err := c.fetchServerInfo(ctx, session)
	if err != nil {
		return err
	}
	if err := c.restoreSubscriptions(ctx, session, info, latency); err != nil {
		if ctx.Err() == nil && session.active() {
			logWebSocketError(ctx, logger, "WebSocket could not restore subscriptions", err)
		}
		return err
	}
	ready(latency)

	refresh := time.NewTicker(5 * time.Minute)
	defer refresh.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-session.done:
			return session.disconnectError()
		case event := <-session.subscriptionLogs:
			attrs := []slog.Attr{slog.String("event", event.kind), slog.Int("bytes", event.size)}
			attrs = append(attrs, event.details...)
			logger.LogAttrs(ctx, slog.LevelDebug, "WebSocket subscription event received", attrs...)
			if event.droppedSubscribers > 0 {
				attrs = append(attrs, slog.Int("dropped_subscribers", event.droppedSubscribers))
				logger.LogAttrs(ctx, slog.LevelWarn, "WebSocket subscription event dropped", attrs...)
			}
		case <-refresh.C:
			if _, _, err := c.fetchServerInfo(ctx, session); err != nil && !session.active() {
				return session.disconnectError()
			}
		}
	}
}

func (c *Connection) fetchServerInfo(ctx context.Context, session *socketSession) (methods.ServerInfo, time.Duration, error) {
	start := time.Now()
	var response methods.ServerInfoResponse
	if err := c.request(ctx, session, methods.NewServerInfoRequest(), &response); err != nil {
		if ctx.Err() == nil && session.active() {
			logWebSocketError(ctx, c.options.Logger, "WebSocket server_info request failed", err)
		}
		return methods.ServerInfo{}, 0, err
	}
	info, err := response.Result.DecodeInfo()
	if err != nil {
		logWebSocketError(ctx, c.options.Logger, "WebSocket server_info response invalid", err)
		return info, 0, err
	}
	if err := c.checkNetworkID(info.NetworkID); err != nil {
		if session.close(ctx) && c.options.Logger != nil {
			c.options.Logger.WarnContext(ctx, err.Error())
		}
		return info, 0, err
	}
	latency := time.Since(start)
	c.mu.Lock()
	if c.session == session && session.active() {
		c.setServerInfo(info, latency)
	}
	c.mu.Unlock()
	return info, latency, nil
}

// setServerInfo requires c.mu. Published server info and endpoint types are immutable.
func (c *Connection) setServerInfo(info methods.ServerInfo, latency time.Duration) {
	c.info, c.latency = cloneServerInfo(info), latency
	c.types = c.configuredTypes
	if info.ClioVersion != "" && !slices.Contains(c.types, "clio") {
		c.types = append(slices.Clone(c.types), "clio")
	}
}

func cloneServerInfo(info methods.ServerInfo) methods.ServerInfo {
	info.AmendmentBlocked = clonePointer(info.AmendmentBlocked)
	info.ClosedLedger = clonePointer(info.ClosedLedger)
	info.LastClose = clonePointer(info.LastClose)
	info.Load = clonePointer(info.Load)
	if info.Load != nil {
		info.Load.JobTypes = slices.Clone(info.Load.JobTypes)
		for i := range info.Load.JobTypes {
			job := &info.Load.JobTypes[i]
			job.PeakTime = clonePointer(job.PeakTime)
			job.AvgTime = clonePointer(job.AvgTime)
			job.InProgress = clonePointer(job.InProgress)
		}
	}
	info.LoadFactor = clonePointer(info.LoadFactor)
	info.LoadFactorLocal = clonePointer(info.LoadFactorLocal)
	info.LoadFactorNet = clonePointer(info.LoadFactorNet)
	info.LoadFactorCluster = clonePointer(info.LoadFactorCluster)
	info.LoadFactorFeeEscalation = clonePointer(info.LoadFactorFeeEscalation)
	info.LoadFactorFeeQueue = clonePointer(info.LoadFactorFeeQueue)
	info.LoadFactorServer = clonePointer(info.LoadFactorServer)
	info.NetworkID = clonePointer(info.NetworkID)
	info.Ports = slices.Clone(info.Ports)
	for i := range info.Ports {
		info.Ports[i].Protocol = slices.Clone(info.Ports[i].Protocol)
	}
	info.StateAccounting = maps.Clone(info.StateAccounting)
	info.ValidatedLedger = clonePointer(info.ValidatedLedger)
	info.ValidatorList = clonePointer(info.ValidatorList)
	info.Raw = slices.Clone(info.Raw)
	return info
}

func (c *Connection) checkNetworkID(reported *models.NetworkID) error {
	if expected := c.endpoint.NetworkID; expected != nil && reported != nil && *expected != *reported {
		return fmt.Errorf("expected network ID %d, got %d", *expected, *reported)
	}
	return nil
}
