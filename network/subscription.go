package network

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/Bithomp/xrpl-go-api/methods"
	"github.com/Bithomp/xrpl-go-api/models"
)

// Stream names for SubscriptionFilter.Streams.
const (
	StreamBookChanges          = "book_changes"
	StreamConsensus            = "consensus"
	StreamLedger               = "ledger"
	StreamManifests            = "manifests"
	StreamPeerStatus           = "peer_status"
	StreamServer               = "server"
	StreamTransactions         = "transactions"
	StreamTransactionsProposed = "transactions_proposed"
	StreamValidations          = "validations"
)

// Notification types reported in Event.Type.
const (
	EventBookChanges        = "bookChanges"
	EventConsensusPhase     = "consensusPhase"
	EventLedgerClosed       = "ledgerClosed"
	EventManifestReceived   = "manifestReceived"
	EventPeerStatusChange   = "peerStatusChange"
	EventServerStatus       = "serverStatus"
	EventTransaction        = "transaction"
	EventValidationReceived = "validationReceived"
)

const (
	subscribeCommand             = "subscribe"
	unsubscribeCommand           = "unsubscribe"
	subscriptionStreams          = "streams"
	subscriptionAccounts         = "accounts"
	subscriptionAccountsProposed = "accounts_proposed"
)

var (
	ErrEmptySubscriptionValue  = errors.New("subscription values must be nonempty")
	ErrEmptySubscriptionFilter = errors.New("subscription filter is empty")
)

// SubscriptionFilter selects streams and accounts on a Connection.
type SubscriptionFilter struct {
	Streams          []string
	Accounts         []string
	AccountsProposed []string
}

type subscriptionKey struct {
	field string
	value string
}

func (f SubscriptionFilter) keys() (map[subscriptionKey]struct{}, error) {
	keys := make(map[subscriptionKey]struct{})
	for field, values := range map[string][]string{
		subscriptionStreams:          f.Streams,
		subscriptionAccounts:         f.Accounts,
		subscriptionAccountsProposed: f.AccountsProposed,
	} {
		for _, value := range values {
			if strings.TrimSpace(value) == "" {
				return nil, ErrEmptySubscriptionValue
			}
			keys[subscriptionKey{field, value}] = struct{}{}
		}
	}
	if len(keys) == 0 {
		return nil, ErrEmptySubscriptionFilter
	}
	return keys, nil
}

var ledgerSubscription = subscriptionKey{subscriptionStreams, StreamLedger}

// Event contains a ledger server notification and its original JSON.
// Data for EventLedgerClosed and EventTransaction can be decoded into
// models.LedgerStream and models.TransactionStream, respectively.
type Event struct {
	Type string
	Data json.RawMessage
}

// Subscription belongs to one caller. Events drops new messages while its
// buffer is full. Unsubscribe or Disconnect closes the channel.
type Subscription struct {
	connection *Connection
	keys       map[subscriptionKey]struct{}
	events     chan Event
}

func (s *Subscription) Events() <-chan Event { return s.events }

// Subscribe starts delivery for a filter. Identical filters share the server
// subscription while retaining an independent channel for each caller.
func (c *Connection) Subscribe(ctx context.Context, filter SubscriptionFilter) (*Subscription, error) {
	keys, err := filter.keys()
	if err != nil {
		return nil, err
	}
	if err := c.lockSubscriptions(ctx); err != nil {
		return nil, err
	}
	defer c.unlockSubscriptions()

	session := c.activeSession()
	if session == nil {
		return nil, ErrDisconnected
	}
	subscription := &Subscription{connection: c, keys: keys, events: make(chan Event, c.options.SubscriptionBuffer)}
	delta := make(map[string][]string)
	c.mu.Lock()
	for key := range keys {
		if c.subscribers[key] == nil {
			c.subscribers[key] = make(map[*Subscription]struct{})
			if key != ledgerSubscription {
				delta[key.field] = append(delta[key.field], key.value)
			}
		}
		c.subscribers[key][subscription] = struct{}{}
	}
	c.mu.Unlock()

	if err := c.changeSubscriptions(ctx, session, subscribeCommand, delta); err != nil {
		c.mu.Lock()
		c.removeSubscription(subscription)
		c.mu.Unlock()
		return nil, err
	}
	return subscription, nil
}

// Unsubscribe removes this caller. The final caller for a stream or account
// releases it on the server. The connection always keeps the ledger stream.
func (s *Subscription) Unsubscribe(ctx context.Context) error {
	c := s.connection
	if err := c.lockSubscriptions(ctx); err != nil {
		return err
	}
	defer c.unlockSubscriptions()

	delta := make(map[string][]string)
	c.mu.RLock()
	for key := range s.keys {
		subscribers := c.subscribers[key]
		if _, exists := subscribers[s]; exists && len(subscribers) == 1 && key != ledgerSubscription {
			delta[key.field] = append(delta[key.field], key.value)
		}
	}
	c.mu.RUnlock()
	if session := c.activeSession(); session != nil {
		if err := c.changeSubscriptions(ctx, session, unsubscribeCommand, delta); err != nil {
			return err
		}
	}

	c.mu.Lock()
	c.removeSubscription(s)
	c.mu.Unlock()
	return nil
}

// removeSubscription requires c.mu. A nil keys map marks a closed subscriber.
func (c *Connection) removeSubscription(s *Subscription) {
	if s.keys == nil {
		return
	}
	for key := range s.keys {
		delete(c.subscribers[key], s)
		if len(c.subscribers[key]) == 0 {
			delete(c.subscribers, key)
		}
	}
	s.keys = nil
	close(s.events)
}

func (c *Connection) lockSubscriptions(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case c.subscriptionGate <- struct{}{}:
		if err := ctx.Err(); err != nil {
			c.unlockSubscriptions()
			return err
		}
		return nil
	}
}

func (c *Connection) unlockSubscriptions() { <-c.subscriptionGate }

func subscriptionParams(values map[string][]string) map[string]any {
	params := make(map[string]any, len(values))
	for field, items := range values {
		slices.Sort(items)
		params[field] = items
	}
	return params
}

func (c *Connection) changeSubscriptions(ctx context.Context, session *socketSession, command string, delta map[string][]string) error {
	if len(delta) == 0 {
		return nil
	}
	request := methods.BaseRequest{Command: command, Params: subscriptionParams(delta)}
	err := c.request(ctx, session, request, nil)
	var responseErr *ResponseError
	if err != nil && !errors.As(err, &responseErr) && !errors.Is(err, errRequestThrottled) {
		// The command may have reached the server. Restore the known local
		// subscriptions on a fresh socket.
		if session.close(ctx) {
			logWebSocketError(ctx, c.options.Logger, "WebSocket "+command+" request failed", err)
		}
	}
	return err
}

func (c *Connection) restoreSubscriptions(ctx context.Context, session *socketSession, info methods.ServerInfo, latency time.Duration) error {
	if err := c.lockSubscriptions(ctx); err != nil {
		return err
	}
	defer c.unlockSubscriptions()
	values := map[string][]string{subscriptionStreams: {StreamLedger}}
	c.mu.RLock()
	for key := range c.subscribers {
		if key != ledgerSubscription {
			values[key.field] = append(values[key.field], key.value)
		}
	}
	c.mu.RUnlock()
	var response methods.SubscribeResponse
	request := methods.BaseRequest{Command: subscribeCommand, Params: subscriptionParams(values)}
	if err := c.request(ctx, session, request, &response); err != nil {
		return err
	}
	state := response.Result.LedgerStream
	if state != nil {
		if err := c.checkNetworkID(state.NetworkID); err != nil {
			return err
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !session.active() {
		return session.disconnectError()
	}
	if state != nil {
		// A notification for the same ledger includes fields absent from the subscribe result.
		if state.LedgerIndex > c.ledger.LedgerIndex || (state.LedgerIndex == c.ledger.LedgerIndex && c.ledger.Type == "") {
			c.ledger = *state
		}
		if c.ledger.NetworkID == nil {
			c.ledger.NetworkID = state.NetworkID
		}
	}
	c.session = session
	c.setServerInfo(info, latency)
	c.online = time.Now()
	return nil
}

func (c *Connection) handleEvent(ctx context.Context, session *socketSession, kind string, data json.RawMessage) {
	var logDetails []slog.Attr
	var droppedSubscribers int
	logs := session.subscriptionLogs
	if logs != nil {
		defer func() {
			// Keep log handlers off the WebSocket reader.
			select {
			case logs <- subscriptionLog{
				kind: kind, size: len(data), details: logDetails, droppedSubscribers: droppedSubscribers,
			}:
			default:
			}
		}()
	}

	var tx models.TransactionStream
	if kind == EventTransaction {
		if err := json.Unmarshal(data, &tx); err != nil {
			return
		}
		if logs != nil {
			if hash := tx.TransactionHash(); hash != "" {
				logDetails = append(logDetails, slog.String("tx_hash", hash))
			}
			if tx.LedgerIndex != 0 {
				logDetails = append(logDetails, slog.Uint64("ledger_index", uint64(tx.LedgerIndex)))
			}
		}
	}

	c.mu.Lock()
	matches := make(map[*Subscription]struct{})
	add := func(key subscriptionKey) {
		for subscription := range c.subscribers[key] {
			matches[subscription] = struct{}{}
		}
	}
	switch kind {
	case EventLedgerClosed:
		var state models.LedgerStream
		if err := json.Unmarshal(data, &state); err != nil {
			c.mu.Unlock()
			return
		}
		if err := c.checkNetworkID(state.NetworkID); err != nil {
			c.mu.Unlock()
			if session.close(ctx) && c.options.Logger != nil {
				c.options.Logger.WarnContext(ctx, err.Error())
			}
			return
		}
		if state.LedgerIndex >= c.ledger.LedgerIndex {
			if state.NetworkID == nil {
				state.NetworkID = c.ledger.NetworkID
			}
			c.ledger = state
		}
		if logs != nil && state.LedgerIndex != 0 {
			logDetails = append(logDetails, slog.Uint64("ledger_index", uint64(state.LedgerIndex)))
			logDetails = append(logDetails, slog.Uint64("txn_count", uint64(state.TxnCount)))
		}
		add(ledgerSubscription)
	case EventTransaction:
		add(subscriptionKey{subscriptionStreams, StreamTransactionsProposed})
		if tx.Validated {
			add(subscriptionKey{subscriptionStreams, StreamTransactions})
		}
		// Both ledger implementations send the transaction and metadata, with
		// no field identifying which account subscriptions matched.
		for _, raw := range []json.RawMessage{tx.Transaction, tx.TxJSON, tx.Meta, tx.Metadata} {
			if len(raw) == 0 {
				continue
			}
			var fields any
			if json.Unmarshal(raw, &fields) == nil {
				visitAccountValues(fields, func(account string) {
					add(subscriptionKey{subscriptionAccountsProposed, account})
					if tx.Validated {
						add(subscriptionKey{subscriptionAccounts, account})
					}
				})
			}
		}
	case EventBookChanges:
		add(subscriptionKey{subscriptionStreams, StreamBookChanges})
	case EventConsensusPhase:
		add(subscriptionKey{subscriptionStreams, StreamConsensus})
	case EventManifestReceived:
		add(subscriptionKey{subscriptionStreams, StreamManifests})
	case EventPeerStatusChange:
		add(subscriptionKey{subscriptionStreams, StreamPeerStatus})
	case EventServerStatus:
		add(subscriptionKey{subscriptionStreams, StreamServer})
	case EventValidationReceived:
		add(subscriptionKey{subscriptionStreams, StreamValidations})
	default:
		add(subscriptionKey{subscriptionStreams, kind})
	}

	for subscription := range matches {
		if len(subscription.events) == cap(subscription.events) {
			droppedSubscribers++
			continue
		}
		event := Event{Type: kind, Data: slices.Clone(data)}
		select {
		case subscription.events <- event:
		default:
			droppedSubscribers++
		}
	}
	c.mu.Unlock()
}

func visitAccountValues(value any, match func(string)) {
	switch value := value.(type) {
	case map[string]any:
		for _, child := range value {
			visitAccountValues(child, match)
		}
	case []any:
		for _, child := range value {
			visitAccountValues(child, match)
		}
	case string:
		match(value)
	}
}
