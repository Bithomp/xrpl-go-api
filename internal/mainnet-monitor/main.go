package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/Bithomp/xrpl-go-api/internal/testconfig"
	"github.com/Bithomp/xrpl-go-api/models"
	"github.com/Bithomp/xrpl-go-api/network"
)

const (
	account     = "rNxp4h8apvRis6mJf9Sh8C6iRxfrDWN7AV"
	reportEvery = 10
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil && ctx.Err() == nil {
		logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
		logger.ErrorContext(ctx, "Mainnet monitor stopped", "error", err)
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

	connection := client.FindConnection(network.ConnectionFilter{})
	if connection == nil {
		return network.ErrDisconnected
	}
	subscription, err := connection.Subscribe(ctx, network.SubscriptionFilter{Streams: []string{network.StreamLedger}})
	if err != nil {
		return fmt.Errorf("subscribe to closed ledgers: %w", err)
	}

	if err := printBalance(ctx, client); err != nil {
		return err
	}

	watchResult := make(chan error)
	go func() {
		watchResult <- watchLedgers(ctx, client, logger.With(slog.String("account", account)), subscription.Events())
	}()
	return <-watchResult
}

func watchLedgers(ctx context.Context, client *network.Client, logger *slog.Logger, events <-chan network.Event) error {
	var first, previous models.LedgerStream
	var count int
	for {
		var event network.Event
		var open bool
		select {
		case <-ctx.Done():
			return nil
		case event, open = <-events:
		}
		if !open {
			return network.ErrDisconnected
		}

		var state models.LedgerStream
		if err := json.Unmarshal(event.Data, &state); err != nil {
			return fmt.Errorf("decode ledgerClosed event: %w", err)
		}
		if state.LedgerIndex <= previous.LedgerIndex || state.LedgerTime == 0 || state.LedgerTime < previous.LedgerTime {
			continue
		}
		if count == 0 {
			first = state
		}
		previous = state
		count++
		if count%reportEvery != 0 {
			continue
		}

		elapsed := time.Duration(state.LedgerTime-first.LedgerTime) * time.Second
		average := elapsed / time.Duration(state.LedgerIndex-first.LedgerIndex)
		fmt.Printf("Ledger %d closed (%s), average close interval %.2fs\n", state.LedgerIndex, state.LedgerHash, average.Seconds())
		if err := printBalance(ctx, client); err != nil && ctx.Err() == nil {
			logger.WarnContext(ctx, "Balance refresh failed", "error", err)
		}
	}
}

func printBalance(ctx context.Context, client *network.Client) error {
	data, err := client.GetAccountInfoData(ctx, account)
	if err != nil {
		return fmt.Errorf("get account balance: %w", err)
	}
	drops, err := strconv.ParseUint(data.Balance, 10, 64)
	if err != nil {
		return fmt.Errorf("parse balance in drops: %w", err)
	}
	_, err = fmt.Printf("%s balance %s XRP (%d drops)\n", data.Account, models.DropsToXRP(drops), drops)
	return err
}
