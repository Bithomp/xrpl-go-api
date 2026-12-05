package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/Bithomp/xrpl-go-api/internal/testconfig"
	"github.com/Bithomp/xrpl-go-api/models"
	"github.com/Bithomp/xrpl-go-api/network"
)

const (
	batchInterval = 30 * time.Second
	batchTimeout  = 45 * time.Second
)

var accounts = [...]string{
	"rNxp4h8apvRis6mJf9Sh8C6iRxfrDWN7AV",
	"rPz2qA93PeRCyHyFCqyNggnyycJR1N4iNf",
	"r9nsQj5fGr1TcDpCGqntaVWYqt53qS7mSN",
	"rPyCQm8E5j78PDbrfKF24fRC7qUAk1kDMZ",
	"rDxJNbV23mu9xsWoQHoBqZQvc77YcbJXwb",
	"rMQ98K56yXJbDGv49ZSmW51sLn94Xe1mu1",
	"rw7m3CtVHwGSdhFjV4MyJozmZJv3DYQnsA",
	"rKNwXQh9GMjaU8uTqKLECsqyib47g5dMvo",
	"raQxZLtqurEXvH5sgijrif7yXMNwvFRkJN",
	"r4nydGjxDBn2VDMqmDxx2oZQGCcEWKPs8F",
}

type balanceResult struct {
	drops uint64
	err   error
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil && ctx.Err() == nil {
		logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
		logger.ErrorContext(ctx, "Mainnet performance monitor stopped", "error", err)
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
		LoadBalancing:     true,
	})
	if err != nil {
		return fmt.Errorf("configure XRP Ledger Mainnet: %w", err)
	}
	defer client.Disconnect()
	if err := client.Connect(ctx); err != nil {
		return fmt.Errorf("connect to XRP Ledger Mainnet: %w", err)
	}

	ticker := time.NewTicker(batchInterval)
	defer ticker.Stop()
	for {
		if err := reportBalances(ctx, client, os.Stdout); err != nil {
			return fmt.Errorf("write balance report: %w", err)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

func reportBalances(ctx context.Context, client *network.Client, output io.Writer) error {
	start := time.Now()
	batchCtx, cancel := context.WithTimeout(ctx, batchTimeout)
	defer cancel()

	var results [len(accounts)]balanceResult
	var requests sync.WaitGroup
	for index, account := range accounts {
		requests.Go(func() {
			data, err := client.GetAccountInfoData(batchCtx, account)
			if err != nil {
				results[index].err = err
				return
			}
			results[index].drops, results[index].err = strconv.ParseUint(data.Balance, 10, 64)
		})
	}
	requests.Wait()
	if ctx.Err() != nil {
		return nil
	}

	if _, err := fmt.Fprintf(output, "Checked %d accounts in %s\n", len(accounts), time.Since(start).Round(time.Millisecond)); err != nil {
		return err
	}
	for index, result := range results {
		if result.err != nil {
			if _, err := fmt.Fprintf(output, "%s error: %v\n", accounts[index], result.err); err != nil {
				return err
			}
			continue
		}
		if _, err := fmt.Fprintf(output, "%s %s XRP\n", accounts[index], models.DropsToXRP(result.drops)); err != nil {
			return err
		}
	}
	return nil
}
