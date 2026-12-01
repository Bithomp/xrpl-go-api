package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/Bithomp/xrpl-go-api/internal/testconfig"
	"github.com/Bithomp/xrpl-go-api/models"
	"github.com/Bithomp/xrpl-go-api/network"
)

const (
	subscribersPerConnection = 2
	connectionCheckInterval  = time.Second
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil && ctx.Err() == nil {
		logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
		logger.ErrorContext(ctx, "Mainnet subscriptions demo stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	config, err := testconfig.Read()
	if err != nil {
		return fmt.Errorf("load test config: %w", err)
	}
	logger, err := config.NewLogger(os.Stderr)
	if err != nil {
		return err
	}
	client, err := network.NewClient(config.Endpoints("mainnet"), network.ClientOptions{
		ConnectionOptions: network.ConnectionOptions{Logger: logger},
	})
	if err != nil {
		return fmt.Errorf("configure XRP Ledger Mainnet: %w", err)
	}
	defer client.Disconnect()
	if err := client.Connect(ctx); err != nil {
		return fmt.Errorf("connect to XRP Ledger Mainnet: %w", err)
	}

	watchConnections(ctx, logger, client.Connections())
	return nil
}

func watchConnections(ctx context.Context, logger *slog.Logger, connections []*network.Connection) {
	filter := network.SubscriptionFilter{Streams: []string{network.StreamLedger}}
	started := make([]int, len(connections))
	var watchers sync.WaitGroup
	defer watchers.Wait()
	ticker := time.NewTicker(connectionCheckInterval)
	defer ticker.Stop()

	for {
		for index, connection := range connections {
			connectionID := index + 1
			for started[index] < subscribersPerConnection && connection.IsConnected() {
				subscriberID := started[index] + 1
				connectionURL := endpointOrigin(connection.URL())
				subscriberLogger := logger.With(
					slog.Int("connection", connectionID),
					slog.String("url", connectionURL),
					slog.Int("subscriber", subscriberID),
				)
				subscription, err := connection.Subscribe(ctx, filter)
				if err != nil {
					if ctx.Err() == nil {
						subscriberLogger.WarnContext(ctx, "Could not subscribe to ledger closes", "error", err)
					}
					break
				}
				started[index]++
				watchers.Go(func() {
					watchLedgerCloses(ctx, subscriberLogger, connectionID, connectionURL, subscriberID, subscription.Events())
				})
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func endpointOrigin(endpoint string) string {
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return "unknown"
	}
	return parsed.Scheme + "://" + parsed.Host
}

func watchLedgerCloses(ctx context.Context, logger *slog.Logger, connection int, connectionURL string, subscriber int, events <-chan network.Event) {
	var previousReceivedAt time.Time
	for {
		var event network.Event
		var open bool
		select {
		case <-ctx.Done():
			return
		case event, open = <-events:
		}
		if !open {
			return
		}
		if event.Type != network.EventLedgerClosed {
			continue
		}
		receivedAt := time.Now()

		var state models.LedgerStream
		if err := json.Unmarshal(event.Data, &state); err != nil {
			logger.WarnContext(ctx, "Could not decode ledgerClosed", "error", err)
			continue
		}
		elapsed := "n/a"
		if !previousReceivedAt.IsZero() {
			elapsed = receivedAt.Sub(previousReceivedAt).Round(time.Millisecond).String()
		}
		previousReceivedAt = receivedAt
		fmt.Printf("connection=%d url=%s subscriber=%d ledger_index=%d ledger_time=%d since_previous_close=%s\n",
			connection, connectionURL, subscriber, state.LedgerIndex, state.LedgerTime, elapsed)
	}
}
