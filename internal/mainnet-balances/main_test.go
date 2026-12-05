package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Bithomp/xrpl-go-api/internal/testledger"
	"github.com/Bithomp/xrpl-go-api/network"
	"github.com/gorilla/websocket"
)

func TestReportBalancesInParallel(t *testing.T) {
	balances := make(map[string]string, len(accounts))
	for index, account := range accounts {
		balances[account] = strconv.Itoa(1_000_000 + index)
	}

	var pending []testledger.Request
	fixture := testledger.New(t, 0, func(request testledger.Request, conn *websocket.Conn) bool {
		if request.Command != "account_info" {
			return false
		}
		pending = append(pending, request)
		if len(pending) == len(accounts) {
			for _, reply := range slices.Backward(pending) {
				testledger.Reply(t, conn, reply, map[string]any{"account_data": map[string]any{
					"Account": reply.Account,
					"Balance": balances[reply.Account],
				}})
			}
		}
		return true
	})

	client, err := network.NewClient([]network.Endpoint{{URL: fixture.URL}}, network.ClientOptions{
		ConnectionOptions: network.ConnectionOptions{RequestTimeout: time.Second},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Disconnect)
	ctx := testledger.Context(t)
	if err := client.Connect(ctx); err != nil {
		t.Fatal(err)
	}

	var output strings.Builder
	if err := reportBalances(ctx, client, &output); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(output.String()), "\n")
	if len(lines) != len(accounts)+1 || !strings.HasPrefix(lines[0], "Checked 10 accounts in ") {
		t.Fatalf("unexpected report\n%s", output.String())
	}
	for index, account := range accounts {
		want := fmt.Sprintf("%s 1.%06d XRP", account, index)
		if lines[index+1] != want {
			t.Errorf("got %q, want %q", lines[index+1], want)
		}
	}
}
