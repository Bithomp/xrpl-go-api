package network

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Bithomp/xrpl-go-api/internal/testledger"
	"github.com/Bithomp/xrpl-go-api/methods"
	"github.com/Bithomp/xrpl-go-api/models"
	"github.com/gorilla/websocket"
)

func TestClientEndpointSelectionAndIsolation(t *testing.T) {
	xrpNetwork := models.NetworkXRPLMainnet
	xahNetwork := models.NetworkXahauMainnet
	xrp := testledger.New(t, xrpNetwork, nil)
	xah := testledger.New(t, xahNetwork, nil)
	unavailable := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(unavailable.Close)
	xrpClient, err := NewClient([]Endpoint{
		{URL: xrp.URL, Type: "history, gateway_balances", NetworkID: &xrpNetwork},
		{URL: "ws" + strings.TrimPrefix(unavailable.URL, "http")},
	}, ClientOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(xrpClient.Disconnect)
	xahClient, err := NewClient([]Endpoint{{URL: xah.URL}}, ClientOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(xahClient.Disconnect)
	ctx := testledger.Context(t)
	if err := xrpClient.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	if err := xahClient.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	xrpConnection := xrpClient.FindConnection(ConnectionFilter{Type: "history, gateway_balances", Strict: true})
	if xrpConnection == nil || xrpConnection.URL() != xrp.URL || xrpConnection.OnlineSince().IsZero() {
		t.Fatal("failed to select the expected XRP endpoint")
	}
	if got := xrpConnection.ServerInfo(); got.BuildVersion != "fixture" || got.CompleteLedgers != "1-10" {
		t.Fatalf("server info: %#v", got)
	}
	if found := xrpClient.FindConnection(ConnectionFilter{URL: xrp.URL, Strict: true}); found != xrpConnection {
		t.Fatal("failed to find endpoint by URL")
	}
	if xrpClient.FindConnection(ConnectionFilter{URL: xah.URL, Strict: true}) != nil {
		t.Fatal("strict URL lookup fell back to another endpoint")
	}
	if found := xrpClient.FindConnection(ConnectionFilter{Type: "missing"}); found != xrpConnection {
		t.Fatal("type lookup failed to fall back to connected endpoint")
	}
	if found := xrpClient.FindConnection(ConnectionFilter{NetworkID: &xrpNetwork}); found != xrpConnection {
		t.Fatal("failed to find XRPL Mainnet by network ID")
	}
	if xrpClient.FindConnection(ConnectionFilter{NetworkID: &xahNetwork}) != nil {
		t.Fatal("network lookup fell back to a different ledger")
	}
	xahConnection := xahClient.FindConnection(ConnectionFilter{NetworkID: &xahNetwork})
	if xahConnection == nil || xahConnection.URL() != xah.URL {
		t.Fatal("failed to select Xahau endpoint")
	}
	xrpClient.Disconnect()
	if xrpConnection.IsConnected() || !xahConnection.IsConnected() {
		t.Fatal("client lifecycle is shared between ledgers")
	}
}

func TestClientDetectsClioType(t *testing.T) {
	var reportsClio atomic.Bool
	reportsClio.Store(true)
	clio := testledger.New(t, 0, func(request testledger.Request, conn *websocket.Conn) bool {
		if request.Command != "server_info" {
			return false
		}
		info := map[string]any{"network_id": 0}
		if reportsClio.Load() {
			info["clio_version"] = "2.8.0"
		}
		testledger.Reply(t, conn, request, map[string]any{"info": info})
		return true
	})
	rippled := testledger.New(t, 0, nil)
	client, err := NewClient([]Endpoint{
		{URL: clio.URL, Type: "history, gateway_balances"},
		{URL: rippled.URL, Type: "history"},
	}, ClientOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Disconnect)
	ctx := testledger.Context(t)
	if err := client.Connect(ctx); err != nil {
		t.Fatal(err)
	}

	connection := client.FindConnection(ConnectionFilter{Type: "history,clio", Strict: true})
	if connection == nil || connection.URL() != clio.URL {
		t.Fatal("expected the detected Clio endpoint")
	}
	if nonClio := client.FindConnection(ConnectionFilter{Type: "!clio", Strict: true}); nonClio == nil || nonClio.URL() != rippled.URL {
		t.Fatal("expected !clio to exclude the detected Clio endpoint")
	}
	types := connection.Types()
	if !slices.Equal(types, []string{"history", "gateway_balances", "clio"}) {
		t.Fatalf("unexpected endpoint types: %v", types)
	}
	types[0] = "changed"
	if connection.Types()[0] != "history" {
		t.Fatal("changing the returned slice changed the connection's types")
	}

	filter := methods.ServerInfoOptions{URL: clio.URL}
	info, err := client.GetServerInfo(ctx, filter)
	if err != nil {
		t.Fatal(err)
	}
	if info.ClioVersion != "2.8.0" || !slices.Equal(connection.Types(), []string{"history", "gateway_balances", "clio"}) {
		t.Fatal("expected the reported Clio version and exactly one Clio tag")
	}
	info.Raw[0] = '!'
	if !json.Valid(connection.ServerInfo().Raw) {
		t.Fatal("changing the returned server info changed the cached response")
	}

	reportsClio.Store(false)
	if _, err := client.GetServerInfo(ctx, filter); err != nil {
		t.Fatal(err)
	}
	if got := connection.Types(); !slices.Equal(got, []string{"history", "gateway_balances"}) {
		t.Fatalf("expected configured types after refresh, got %v", got)
	}
	if client.FindConnection(ConnectionFilter{Type: "clio", Strict: true}) != nil {
		t.Fatal("expected the detected Clio tag to be removed")
	}
}

func TestClientGetServerInfo(t *testing.T) {
	var serverInfoRequests atomic.Int32
	unavailable := testledger.New(t, 21337, func(request testledger.Request, conn *websocket.Conn) bool {
		if request.Command != "server_info" || serverInfoRequests.Add(1) == 1 {
			return false
		}
		testledger.Close(t, conn)
		return true
	})
	available := testledger.New(t, 21337, func(request testledger.Request, conn *websocket.Conn) bool {
		if request.Command != "server_info" {
			return false
		}
		testledger.Reply(t, conn, request, map[string]any{"info": map[string]any{
			"build_version": "fixture", "server_state": "full", "network_id": 21337, "load_factor": 2,
			"validated_ledger": map[string]any{"seq": 10, "base_fee_xrp": 0.00001},
			"state_accounting": map[string]any{"full": map[string]string{"duration_us": "100", "transitions": "1"}},
			"ports":            []map[string]any{{"port": "443", "protocol": []string{"wss"}}},
			"extension":        "fixture-server-value",
		}})
		return true
	})

	client, err := NewClient([]Endpoint{
		{URL: unavailable.URL, Type: "clio"},
		{URL: available.URL, Type: "history,last_close"},
	}, ClientOptions{LoadBalancing: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Disconnect)
	ctx := testledger.Context(t)
	if _, err := client.GetServerInfo(ctx); !errors.Is(err, ErrDisconnected) {
		t.Fatalf("expected disconnected error, got %v", err)
	}
	if err := client.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	for _, server := range []*testledger.Server{unavailable, available} {
		testledger.NextRequest(t, server, "server_info")
		testledger.NextRequest(t, server, "subscribe")
	}

	info, err := client.GetServerInfo(ctx)
	if err != nil {
		t.Fatal(err)
	}
	testledger.NextRequest(t, unavailable, "server_info")
	testledger.NextRequest(t, available, "server_info")
	var raw struct{ Extension string }
	if err := json.Unmarshal(info.Raw, &raw); err != nil || raw.Extension != "fixture-server-value" ||
		info.LoadFactor == nil || *info.LoadFactor != 2 ||
		info.BuildVersion != "fixture" || info.ServerState != "full" || info.NetworkID == nil || *info.NetworkID != 21337 {
		t.Fatalf("unexpected server info: %+v", info)
	}
	if info.ValidatedLedger == nil || info.ValidatedLedger.Seq != 10 || info.ValidatedLedger.BaseFeeXRP != 0.00001 ||
		info.StateAccounting["full"].DurationUS != "100" || len(info.Ports) != 1 || !slices.Equal(info.Ports[0].Protocol, []string{"wss"}) {
		t.Fatalf("unexpected server info details: %+v", info)
	}

	*info.LoadFactor = 3
	info.ValidatedLedger.Seq = 11
	delete(info.StateAccounting, "full")
	info.Ports[0].Protocol[0] = "ws"
	connection := client.Connections()[1]
	snapshot := connection.ServerInfo()
	if snapshot.LoadFactor == nil || *snapshot.LoadFactor != 2 || snapshot.ValidatedLedger == nil || snapshot.ValidatedLedger.Seq != 10 ||
		snapshot.StateAccounting["full"].DurationUS != "100" || len(snapshot.Ports) != 1 || !slices.Equal(snapshot.Ports[0].Protocol, []string{"wss"}) {
		t.Fatal("modifying the client result changed the cached server info")
	}
	snapshot.Ports[0].Protocol[0] = "ws"
	if connection.ServerInfo().Ports[0].Protocol[0] != "wss" {
		t.Fatal("modifying the snapshot changed the cached server info")
	}

	var noOverride *Connection
	if _, err := client.GetServerInfo(ctx, methods.ServerInfoOptions{
		URL: available.URL, Type: "history,!clio", Connection: noOverride,
	}); err != nil {
		t.Fatal(err)
	}
	testledger.NextRequest(t, available, "server_info")
	if _, err := client.GetServerInfo(ctx, methods.ServerInfoOptions{URL: available.URL, Type: "clio"}); !errors.Is(err, ErrDisconnected) {
		t.Fatalf("expected no matching endpoint, got %v", err)
	}
	if _, err := client.GetServerInfo(ctx, methods.ServerInfoOptions{URL: unavailable.URL, Connection: client.Connections()[1]}); err != nil {
		t.Fatal(err)
	}
	testledger.NextRequest(t, available, "server_info")

	requester := struct{ methods.Requester }{client.Connections()[1]}
	if _, err := client.GetServerInfo(ctx, methods.ServerInfoOptions{Connection: requester}); err != nil {
		t.Fatal(err)
	}
	testledger.NextRequest(t, available, "server_info")
}
