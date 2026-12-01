// Package network connects to XRP Ledger and Xahau WebSocket servers.
package network

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Bithomp/xrpl-go-api/methods"
	"github.com/Bithomp/xrpl-go-api/models"
)

var (
	ErrNoEndpoints       = errors.New("at least one endpoint is required")
	ErrTooManyParameters = errors.New("too many parameters")
)

type ClientOptions struct {
	ConnectionOptions
	LoadBalancing bool // Rotate through eligible endpoints instead of preferring lower latency.
}

type ConnectionFilter struct {
	URL       string
	Type      string // Comma-separated tags required on the endpoint. Prefix a tag with ! to exclude it.
	NetworkID *models.NetworkID
	Strict    bool // Require URL and type matches instead of falling back to another endpoint.
}

// Client owns an independent set of connections. Supply endpoints for the same
// ledger network, or specify a network ID when selecting a connection.
type Client struct {
	connections []*Connection
	balance     bool
	next        atomic.Uint64
	lifecycle   sync.Mutex
}

func NewClient(endpoints []Endpoint, options ClientOptions) (*Client, error) {
	if len(endpoints) == 0 {
		return nil, ErrNoEndpoints
	}
	client := &Client{balance: options.LoadBalancing}
	for index, endpoint := range endpoints {
		connection, err := NewConnection(endpoint, options.ConnectionOptions)
		if err != nil {
			return nil, fmt.Errorf("endpoint %d: %w", index+1, err)
		}
		client.connections = append(client.connections, connection)
	}
	return client, nil
}

func (c *Client) Connections() []*Connection {
	return slices.Clone(c.connections)
}

// Connect starts every endpoint in parallel. It succeeds if at least one
// endpoint connects. Failed endpoints keep retrying until Disconnect.
func (c *Client) Connect(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c.lifecycle.Lock()
	results := make(chan error, len(c.connections))
	for _, connection := range c.connections {
		run := connection.start()
		go func() { results <- connection.waitForConnection(ctx, run) }()
	}
	c.lifecycle.Unlock()
	var failures []error
	for range c.connections {
		if err := <-results; err != nil {
			failures = append(failures, err)
		}
	}
	if len(failures) == len(c.connections) {
		return errors.Join(failures...)
	}
	return nil
}

func (c *Client) Disconnect() {
	c.lifecycle.Lock()
	defer c.lifecycle.Unlock()
	var group sync.WaitGroup
	for _, connection := range c.connections {
		group.Go(connection.Disconnect)
	}
	group.Wait()
}

// requestRead retries read-only commands on another endpoint after a transport failure.
func (c *Client) requestRead(ctx context.Context, request methods.BaseRequest, response any) error {
	return c.readFromConnections(ctx, ConnectionFilter{}, func(connection *Connection) error {
		return connection.Request(ctx, request, response)
	})
}

func (c *Client) readFromConnections(ctx context.Context, filter ConnectionFilter, request func(*Connection) error) error {
	if c == nil {
		return ErrDisconnected
	}
	lastErr := ErrDisconnected
	for _, connection := range c.FindConnections(filter) {
		err := request(connection)
		switch {
		case err == nil:
			return nil
		case ctx.Err() != nil:
			return ctx.Err()
		case errors.Is(err, ErrDisconnected), errors.Is(err, ErrRateLimited), errors.Is(err, context.DeadlineExceeded):
			lastErr = err
		default:
			return err
		}
	}
	return lastErr
}

// FindConnection returns a connected endpoint matching the filter, if any.
// A requested network ID always requires a known match.
func (c *Client) FindConnection(filter ConnectionFilter) *Connection {
	connections := c.FindConnections(filter)
	if len(connections) == 0 {
		return nil
	}
	return connections[0]
}

type connectionCandidate struct {
	connection *Connection
	latency    time.Duration
}

// FindConnections returns eligible connected endpoints in preference order.
// A requested network ID always requires a known match.
func (c *Client) FindConnections(filter ConnectionFilter) []*Connection {
	var matches, fallback []connectionCandidate
	for _, connection := range c.connections {
		connection.mu.RLock()
		active := connection.session != nil && connection.session.active()
		networkID := connection.networkID()
		latency := connection.latency
		types := connection.types
		connection.mu.RUnlock()
		if !active || (filter.NetworkID != nil && (networkID == nil || *filter.NetworkID != *networkID)) {
			continue
		}
		candidate := connectionCandidate{connection, latency}
		if (filter.URL == "" || filter.URL == connection.URL()) && matchesEndpointType(filter.Type, types) {
			matches = append(matches, candidate)
		}
		fallback = append(fallback, candidate)
	}
	if len(matches) == 0 && !filter.Strict {
		matches = fallback
	}
	if len(matches) > 1 && !c.balance {
		slices.SortStableFunc(matches, func(a, b connectionCandidate) int {
			return cmp.Compare(a.latency, b.latency)
		})
	}
	connections := make([]*Connection, len(matches))
	if len(matches) == 0 {
		return connections
	}
	var start int
	if c.balance {
		start = int((c.next.Add(1) - 1) % uint64(len(matches)))
	}
	for i := range connections {
		connections[i] = matches[(start+i)%len(matches)].connection
	}
	return connections
}

func matchesEndpointType(filter string, tags []string) bool {
	if filter == "" {
		return !slices.Contains(tags, "$requiredType")
	}
	for tag := range strings.SplitSeq(filter, ",") {
		tag = strings.TrimSpace(tag)
		want := !strings.HasPrefix(tag, "!")
		if slices.Contains(tags, strings.TrimPrefix(tag, "!")) != want {
			return false
		}
	}
	return true
}
