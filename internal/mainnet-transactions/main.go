package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/Bithomp/xrpl-go-api/internal/testconfig"
	"github.com/Bithomp/xrpl-go-api/models"
	"github.com/Bithomp/xrpl-go-api/network"
)

const transactionBuffer = 1024

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil && ctx.Err() == nil {
		logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
		logger.ErrorContext(ctx, "Mainnet transaction monitor stopped", "error", err)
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
		ConnectionOptions: network.ConnectionOptions{
			Logger:             logger,
			SubscriptionBuffer: transactionBuffer,
		},
	})
	if err != nil {
		return fmt.Errorf("configure XRP Ledger Mainnet: %w", err)
	}
	defer client.Disconnect()
	if err := client.Connect(ctx); err != nil {
		return fmt.Errorf("connect to XRP Ledger Mainnet: %w", err)
	}

	connection := client.FindConnection(network.ConnectionFilter{})
	if connection == nil {
		return network.ErrDisconnected
	}
	subscription, err := connection.Subscribe(ctx, network.SubscriptionFilter{Streams: []string{network.StreamTransactions}})
	if err != nil {
		return fmt.Errorf("subscribe to transactions: %w", err)
	}
	return watchTransactions(ctx, logger, subscription.Events(), os.Stdout)
}

func watchTransactions(ctx context.Context, logger *slog.Logger, events <-chan network.Event, output io.Writer) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case event, open := <-events:
			if !open {
				return network.ErrDisconnected
			}
			if event.Type != network.EventTransaction {
				continue
			}
			var tx models.TransactionStream
			if err := json.Unmarshal(event.Data, &tx); err != nil {
				logger.WarnContext(ctx, "Could not decode transaction notification", "error", err)
				continue
			}
			hash := tx.TransactionHash()
			if hash == "" || tx.LedgerIndex == 0 {
				logger.WarnContext(ctx, "Transaction notification missing ledger index or hash")
				continue
			}
			if _, err := fmt.Fprintf(output, "ledger_index=%d tx_hash=%s\n", tx.LedgerIndex, hash); err != nil {
				return fmt.Errorf("write transaction report: %w", err)
			}
		}
	}
}
