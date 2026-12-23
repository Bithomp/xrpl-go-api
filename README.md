# @Bithomp/xrpl-go-api A Bithomp Go library for XRPL

[![Go Report Card](https://goreportcard.com/badge/github.com/Bithomp/xrpl-go-api)](https://goreportcard.com/report/github.com/Bithomp/xrpl-go-api) [![GoDoc](https://pkg.go.dev/badge/github.com/Bithomp/xrpl-go-api?status.svg)](https://pkg.go.dev/github.com/Bithomp/xrpl-go-api)

## WebSocket client

Create a client with endpoints for one ledger network. Each client owns one connection per endpoint. Use a separate client for Xahau, for example with the endpoint `wss://xahau.network`.

```go
import "github.com/Bithomp/xrpl-go-api/network"

client, err := network.NewClient([]network.Endpoint{
    {URL: "wss://s1.ripple.com"},
    {URL: "wss://s2.ripple.com"},
}, network.ClientOptions{})
if err != nil {
    return err
}
defer client.Disconnect()

if err := client.Connect(ctx); err != nil {
    return err
}
info, err := client.GetAccountInfo(ctx, "rG1QQv2nh2gr7RCZ1P8YYcBUKCCN633jCn")
if err != nil {
    return err
}
fmt.Println(info.AccountData.Balance) // Balance in drops.
```

`client.GetAccountInfoData` returns the account object as `*models.AccountData`. Both client methods default to the validated ledger and accept an optional `methods.AccountInfoOptions`, including a ledger index or hash and a signer-list flag. For direct connection requests, build a `methods.BaseRequest` from `methods.AccountInfoRequest` with its `BaseRequest()` method.

`client.IsActivated(ctx, account)` checks the validated ledger using `GetAccountInfo`. It returns `true, nil` for an existing account, `false, nil` for `actNotFound`, and `false, err` for any other failure.

Use `data.GetSettings(models.AccountSettingsOptions{})` to decode XRPL Mainnet account settings. Set `Network` to `models.NetworkXahauMainnet`, `models.NetworkXahauTestnet`, or `models.NetworkXahauJSHooks` for the corresponding Xahau network. Settings include every flag for the selected network, including disabled flags. Request `SignerLists: true` when you need the `blackholed` setting, which depends on the server returning signer-list data.

`blackholed` is true when the master key is disabled, the regular key is a known blackhole address, and every signer list falls below its quorum after excluding known blackhole signers. An explicitly empty signer-list array also satisfies the signer-list condition.

With `SignerLists: true`, `data.SignerLists` contains typed `models.SignerList` entries. Use `models.ParseSignerListFlags(list.Flags)` to decode `OneOwnerCount`.

Use `models.LedgerIndexNumber(12345)` for a ledger sequence, or choose `models.LedgerValidated`, `models.LedgerClosed`, or `models.LedgerCurrent` for a string selector.

Set `methods.BaseRequest.APIVersion` to select a version for a single request. By default, requests use the connection's configured API version, which defaults to 1.

`client.GetServerInfo(ctx)` sends a fresh `server_info` request and returns a `*methods.ServerInfo` with typed ledger, load, and server-state fields. `Raw` preserves the original info object. Pass `methods.ServerInfoOptions` to select an endpoint by URL, type tags, or an explicit connection. Use `methods.ServerInfoResponse` to decode a full response envelope.

`connection.Types()` returns the endpoint's configured and detected tags as a slice. A server that reports `clio_version` gains the `clio` tag, which can be used in type filters such as `clio` or `!clio`.

Set `Endpoint.NetworkID` to `new(models.NetworkXRPLMainnet)` to check the network ID when the server reports one. Use the same type in `ConnectionFilter.NetworkID` to select a connection by network.

Use `client.FindConnection(network.ConnectionFilter{})` to get a connected endpoint, then call `connection.Subscribe(ctx, network.SubscriptionFilter{Streams: []string{network.StreamLedger}})`. Read notifications from `subscription.Events()` and compare `event.Type` with constants such as `network.EventLedgerClosed`. Call `subscription.Unsubscribe(ctx)` when finished. Each caller has its own buffer. New events are dropped when that buffer fills. The connection keeps the ledger stream active and restores shared subscriptions after reconnecting.

### Logging

Pass a Go `*slog.Logger` in `network.ConnectionOptions.Logger` for optional logging. Each connection adds a `url` attribute containing the endpoint scheme and host. Configure the handler with `slog.LevelDebug` for request timing and subscription event metadata, including `tx_hash` on transaction events. Use `slog.LevelInfo` for connection events. Reconnects, throttling, and subscription buffer overflows are logged at `slog.LevelWarn`. Each overflow warning includes the event type and `dropped_subscribers`, the number of subscribers that missed that event. Subscription logs may be dropped when the log buffer fills.

```go
logger := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
options := network.ClientOptions{
    ConnectionOptions: network.ConnectionOptions{Logger: logger},
}
```

## Mainnet monitor

Run `go run ./internal/mainnet-monitor` from the project root with `config/test.json` in place. The monitor prints the account's XRP balance at startup and fetches it again after each tenth-ledger report. The average interval uses ledger timestamps and indexes since the first observed close. Press Ctrl+C to stop.

Run `go run ./internal/mainnet-performance-monitor` to check ten mainnet accounts in parallel. It prints the batch duration and each address with its XRP balance at startup and every minute. Press Ctrl+C to stop.

Run `go run ./internal/mainnet-subscriptions` to start five local subscribers per available mainnet connection. Each report includes the connection number, endpoint origin, subscriber ID, ledger index, and server-reported close time. The final field shows the interval between local event arrivals for that subscriber, rounded to milliseconds. The first report shows `n/a` for the interval. Press Ctrl+C to stop.

Run `go run ./internal/mainnet-transactions` to watch the validated transactions stream on one connected Mainnet endpoint. It prints `ledger_index` and `tx_hash` for each received transaction. Press Ctrl+C to stop.

The mainnet examples read `log.level` from `config/test.json`. Set it to `debug`, `info`, or `warn`. The default is `warn`. JSON logs go to stderr and reports go to stdout.

# Tests

```Shell
go test -v ./...
```

The live XRP Ledger Testnet and Xahau Mainnet smoke tests use the project root's git-ignored `config/test.json`. They run when the file is present and skip when it is absent. You can use the test config from your local TypeScript checkout.

```sh
go test -run '^TestLiveLedgers$' -v ./network
```

# clean package

```Shell
go clean -i ./...

# To import all the necessary modules
go mod tidy

# To update the modules
go get -u ./...
```

Generate address and seed

```Go
package main

import (
  "fmt"
  "github.com/Bithomp/xrpl-go-api/crypto"
  "github.com/Bithomp/xrpl-go-api/wallet"
)

func main() {
  // Generate an address and seed
  seed, address, _ := wallet.Generate(crypto.ALGORITHM_ED25519)
  fmt.Println("Address: ", address)
  fmt.Println("Seed: ", seed)
}
```

## Address codec

The deprecated `address_codec` package remains available throughout v0.x and will be removed in v1.0.0.
To migrate, change the import to `github.com/Bithomp/xrpl-go-api/codec/addresscodec` and replace `address_codec.` with `addresscodec.`. Function signatures are unchanged.

If you use `ACCOUNT_ID`, `ACCOUNT_PUBLIC_KEY`, or `NODE_PUBLIC`, switch to `AccountAddressPrefix`, `AccountPublicKeyPrefix`, or `NodePublicKeyPrefix`, respectively. The new package uses fixed X-address prefixes.

For raw 20-byte account IDs, import `github.com/Bithomp/xrpl-go-api/codec/xaddress`. Use `xaddress.Encode(accountID, tag, test)` to build an X-address. `xaddress.Decode(address)` returns the account ID, optional tag, test network flag, and error. A nil tag means no tag was supplied. A pointer to zero represents tag zero.

Convert classic address to X-address

```Go
package main

import (
  "fmt"
  "github.com/Bithomp/xrpl-go-api/codec/addresscodec"
)

func main() {
  // Convert classic address to X-address
  xAddress := addresscodec.ClassicAddressToXAddress("rsuUjfWxrACCAwGQDsNeZUhpzXf1n1NK5Z", nil, false)
  fmt.Println("xAddress: ", xAddress) // X7czuu79XJ4GHhN5bsHDNyNjCrDFgjXw9rE9ELS86d47DXo
}
```

Convert node public to classic address

```Go
package main

import (
  "fmt"
  "github.com/Bithomp/xrpl-go-api/codec/addresscodec"
)

func main() {
  // Convert node public to classic address
  rAddress, err := addresscodec.NodePublicToClassicAddress("nHBtDzdRDykxiuv7uSMPTcGexNm879RUUz5GW4h1qgjbtyvWZ1LE")
  if err != nil {
    panic(err)
  }
  fmt.Println("rAddress: ", rAddress) // rHiJahydBswnAUMZk5yhTjTvcjBE1fXAGh
}
```

Convert node public to X-address

```Go
package main

import (
  "fmt"
  "github.com/Bithomp/xrpl-go-api/codec/addresscodec"
)

func main() {
  // Convert node public to X-address
  xAddress := addresscodec.NodePublicToXAddress("nHBtDzdRDykxiuv7uSMPTcGexNm879RUUz5GW4h1qgjbtyvWZ1LE", nil, false)
  fmt.Println("xAddress: ", xAddress) // XVQT4qc3xZCA2agKHNTvqRNMKknq8BDqhRnEX6o9mV1GPC5
}
```
