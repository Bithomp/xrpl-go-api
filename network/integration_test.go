package network_test

import (
	"context"
	"testing"
	"time"

	"github.com/Bithomp/xrpl-go-api/internal/testconfig"
	"github.com/Bithomp/xrpl-go-api/network"
)

// TestLiveLedgers uses the same connection configuration as Bithomp/xrpl-api.
func TestLiveLedgers(t *testing.T) {
	config := testconfig.Load(t)

	for _, ledgerNetwork := range []struct {
		name    string
		account string
	}{
		{"testnet", "rHb9CJAWyB4rj91VRWn96DkukG4bwdtyTh"},
		{"xahau", "rwietsevLFg8XSmG3bEZzFein1g8RBqWDZ"},
	} {
		t.Run(ledgerNetwork.name, func(t *testing.T) {
			client, err := network.NewClient(config.Endpoints(ledgerNetwork.name), network.ClientOptions{})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(client.Disconnect)
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if err := client.Connect(ctx); err != nil {
				t.Fatal(err)
			}
			connection := client.FindConnection(network.ConnectionFilter{})
			if connection == nil || len(connection.ServerInfo().Raw) == 0 {
				t.Fatal("expected connected endpoint with server info")
			}
			serverInfo, err := client.GetServerInfo(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if len(serverInfo.Raw) == 0 {
				t.Fatal("expected server_info result")
			}
			subscription, err := connection.Subscribe(ctx, network.SubscriptionFilter{Streams: []string{network.StreamLedger}})
			if err != nil {
				t.Fatal(err)
			}
			info, err := client.GetAccountInfo(ctx, ledgerNetwork.account)
			if err != nil {
				t.Fatal(err)
			}
			data, err := client.GetAccountInfoData(ctx, ledgerNetwork.account)
			if err != nil {
				t.Fatal(err)
			}
			if !info.Validated || info.AccountData.Account != ledgerNetwork.account || data.Account != ledgerNetwork.account || data.Balance == "" {
				t.Fatal("expected validated account information with a balance")
			}
			select {
			case event := <-subscription.Events():
				if event.Type != network.EventLedgerClosed {
					t.Fatalf("got event type %q", event.Type)
				}
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			if err := subscription.Unsubscribe(ctx); err != nil {
				t.Fatal(err)
			}
		})
	}
}
