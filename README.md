# xrpl-go-api

[![Go Report Card](https://goreportcard.com/badge/github.com/Bithomp/xrpl-go-api)](https://goreportcard.com/report/github.com/Bithomp/xrpl-go-api) [![Go Reference](https://pkg.go.dev/badge/github.com/Bithomp/xrpl-go-api.svg)](https://pkg.go.dev/github.com/Bithomp/xrpl-go-api)

Bithomp's Go library for the XRP Ledger (XRPL) and Xahau. Query accounts, watch ledger events over WebSocket, generate wallets, and convert addresses.

[Quick start](#quick-start) · [Accounts](#accounts) · [WebSocket client](#websocket-client) · [Wallets](#wallets) · [Address codec](#address-codec) · [MPToken IDs](#parse-an-mptoken-issuance-id) · [Monitors](#monitors) · [Tests](#tests)

## Quick start

Use **Go 1.26 or later**. In a new directory, run the following commands to try the examples from the `main` branch. Skip `go mod init` if you already have a Go module.

```sh
go mod init example.com/balance
go get github.com/Bithomp/xrpl-go-api/network@main github.com/Bithomp/xrpl-go-api/wallet@main
```

Save this program as `main.go` and run `go run .`. It connects to XRPL Mainnet and prints the account's balance in drops from the latest validated ledger.

```go
package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/Bithomp/xrpl-go-api/network"
)

const account = "rNxp4h8apvRis6mJf9Sh8C6iRxfrDWN7AV"

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	endpoints := []network.Endpoint{
		{URL: "wss://s1.ripple.com"},
		{URL: "wss://s2.ripple.com"},
	}
	client, err := network.NewClient(endpoints, network.ClientOptions{})
	if err != nil {
		return err
	}
	defer client.Disconnect()

	if err := client.Connect(ctx); err != nil {
		return err
	}

	// Read the balance.
	info, err := client.GetAccountInfo(ctx, account)
	if err != nil {
		return err
	}
	fmt.Printf("Ledger %d: %s drops\n", info.LedgerIndex, info.AccountData.Balance)
	return nil
}
```

Reuse one client per network. Each endpoint gets its own connection. `Connect` succeeds if at least one endpoint connects. The client retries failed connections until you call `Disconnect`.

For **Xahau Mainnet**, use `wss://xahau.network` and an account on that network, such as `rwietsevLFg8XSmG3bEZzFein1g8RBqWDZ`.

## Accounts

To try either example, replace the balance lookup in `run` and keep the final `return nil`.

### Check whether an account exists

```go
active, err := client.IsActivated(ctx, account)
if err != nil {
	return err
}
fmt.Println("Activated:", active)
```

`IsActivated` checks the validated ledger. Only `actNotFound` returns `false` without an error. A timeout or another server error leaves the account's status unknown.

### Read account settings and signer lists

Use `GetAccountInfoData` when you only need the `*models.AccountData` object. Use `GetAccountInfo` when you also need the ledger index, hash, or validation status.

Add `github.com/Bithomp/xrpl-go-api/methods` and `github.com/Bithomp/xrpl-go-api/models` to the imports.

```go
data, err := client.GetAccountInfoData(ctx, account, methods.AccountInfoOptions{
	SignerLists: true,
})
if err != nil {
	return err
}

settings := data.GetSettings(models.AccountSettingsOptions{
	Network: models.NetworkXRPLMainnet,
})
fmt.Println("Requires destination tag:", settings.RequireDestTag)
if settings.Blackholed != nil {
	fmt.Println("Blackholed:", *settings.Blackholed)
}

for _, list := range data.SignerLists {
	flags := models.ParseSignerListFlags(list.Flags)
	fmt.Println("Quorum:", list.SignerQuorum, "OneOwnerCount:", flags.OneOwnerCount)
}
```

`GetSettings` defaults to XRPL Mainnet. For Xahau, select `models.NetworkXahauMainnet`, `models.NetworkXahauTestnet`, or `models.NetworkXahauJSHooks`. Flags unavailable on the selected network are `nil`.

`Blackholed` is `nil` if the server omits signer lists. It is true when all three conditions hold.

- The master key is disabled.
- The regular key is a known blackhole address.
- The server returned an empty array, or no signer list can reach quorum after excluding known blackhole signers.

### Choose a ledger

Both account methods accept one optional `methods.AccountInfoOptions` value.

| To read from | Set this option |
| --- | --- |
| Latest validated ledger (default) | `LedgerIndex: models.LedgerValidated` |
| Most recently closed ledger | `LedgerIndex: models.LedgerClosed` |
| Current open ledger | `LedgerIndex: models.LedgerCurrent` |
| Specific ledger sequence | `LedgerIndex: models.LedgerIndexNumber(12345)` |
| Specific ledger hash | `LedgerHash: hash` |

If you supply both a hash and an index, the hash takes precedence.

## WebSocket client

### Watch the next ledger close

Replace the balance lookup in `run` with this snippet. Keep the final `return nil` and add imports for `encoding/json` and `github.com/Bithomp/xrpl-go-api/models`.

```go
conn := client.FindConnection(network.ConnectionFilter{})
if conn == nil {
	return network.ErrDisconnected
}

sub, err := conn.Subscribe(ctx, network.SubscriptionFilter{
	Streams: []string{network.StreamLedger},
})
if err != nil {
	return err
}
defer sub.Unsubscribe(context.Background())

select {
case <-ctx.Done():
	return ctx.Err()
case event, ok := <-sub.Events():
	if !ok {
		return network.ErrDisconnected
	}
	var ledger models.LedgerStream
	if err := json.Unmarshal(event.Data, &ledger); err != nil {
		return err
	}
	fmt.Printf("Ledger %d closed with %d transactions\n", ledger.LedgerIndex, ledger.TxnCount)
}
```

For multiple streams, check `event.Type` before decoding, for example against `network.EventLedgerClosed` or `network.EventTransaction`.

Each subscriber has its own buffer (32 events by default). When a buffer fills, that subscriber misses new events until space frees up. The connection shares overlapping subscriptions, keeps the ledger stream active, and restores subscriptions after reconnecting.

### Inspect a server

This example fetches fresh server information from a non-Clio endpoint. Import `github.com/Bithomp/xrpl-go-api/methods` and use the snippet in place of the balance lookup.

```go
server, err := client.GetServerInfo(ctx, methods.ServerInfoOptions{
	Type: "!clio",
})
if err != nil {
	return err
}
fmt.Println("Version:", server.BuildVersion)
fmt.Println("State:", server.ServerState)
```

- Omit the options to query any eligible endpoint. Select one by `URL`, `Type`, or an explicit `Connection`. An explicit connection takes precedence.
- `conn.Types()` includes configured and detected tags. A server reporting `clio_version` gains the `clio` tag.
- `server.Raw` preserves the original info object. Use `methods.ServerInfoResponse` for the full response envelope.
- Set `Endpoint.NetworkID` to `new(models.NetworkXRPLMainnet)` to check a server's reported network ID. Set `ConnectionFilter.NetworkID` to require a known match when selecting a connection.

For a direct request, build a `methods.AccountInfoRequest`, call its `BaseRequest()` method, and pass the result to `conn.Request`. Set `BaseRequest.APIVersion` to override the connection's API version (default 1) for that request.

### Enable structured logging

Import `log/slog` and `os`. Replace the `network.NewClient` line in the quick start with the following code.

```go
handler := slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{
	Level: slog.LevelInfo,
})
client, err := network.NewClient(endpoints, network.ClientOptions{
	ConnectionOptions: network.ConnectionOptions{
		Logger: slog.New(handler),
	},
})
```

| Level | Events |
| --- | --- |
| `slog.LevelDebug` | Request timing and subscription metadata, including `tx_hash` for transactions |
| `slog.LevelInfo` | Connection lifecycle |
| `slog.LevelWarn` | Reconnects, throttling, and buffer overflows |

The `url` field includes the endpoint scheme and host. Overflow warnings include the event type and `dropped_subscribers` count. Subscription logs can also be dropped if the log buffer fills.

## Wallets

The wallet and address examples run offline. Replace `main.go` in the quick start with one complete example at a time and run `go run .`.

`wallet.Generate` returns a seed, a classic address, and an error. This example discards the seed and prints only the address. **Do not fund this address.** You need the seed to use the wallet later.

```go
package main

import (
	"fmt"
	"log"

	"github.com/Bithomp/xrpl-go-api/crypto"
	"github.com/Bithomp/xrpl-go-api/wallet"
)

func main() {
	_, address, err := wallet.Generate(crypto.ALGORITHM_ED25519)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(address)
}
```

## Address codec

### Convert a classic address to an X-address

The second argument is an optional destination tag. Use `nil` to omit it or `new(uint32(0))` for tag zero. The last argument selects Mainnet (`false`) or a test network (`true`).

```go
package main

import (
	"fmt"
	"log"

	"github.com/Bithomp/xrpl-go-api/codec/addresscodec"
)

func main() {
	const classic = "rsuUjfWxrACCAwGQDsNeZUhpzXf1n1NK5Z"
	address := addresscodec.ClassicAddressToXAddress(classic, nil, false)
	if address == "" {
		log.Fatal("invalid classic address")
	}
	fmt.Println(address)
	// X7czuu79XJ4GHhN5bsHDNyNjCrDFgjXw9rE9ELS86d47DXo
}
```

### Convert a node public key to both address formats

Replace the body of `main` in the previous example.

```go
const key = "nHBtDzdRDykxiuv7uSMPTcGexNm879RUUz5GW4h1qgjbtyvWZ1LE"

classic, err := addresscodec.NodePublicToClassicAddress(key)
if err != nil {
	log.Fatal(err)
}
fmt.Println(classic) // rHiJahydBswnAUMZk5yhTjTvcjBE1fXAGh

address := addresscodec.NodePublicToXAddress(key, nil, false)
fmt.Println(address) // XVQT4qc3xZCA2agKHNTvqRNMKknq8BDqhRnEX6o9mV1GPC5
```

For raw 20-byte account IDs, import `github.com/Bithomp/xrpl-go-api/codec/xaddress`. Use `xaddress.Encode(accountID, tag, test)` to build an X-address. `xaddress.Decode(address)` returns the account ID, optional tag, test network flag, and error.

### Migrate from `address_codec`

The deprecated package remains available throughout v0.x and is scheduled for removal in v1.0.0. Import `github.com/Bithomp/xrpl-go-api/codec/addresscodec` and replace `address_codec.` with `addresscodec.`. Function signatures are unchanged. X-address prefixes are fixed.

| Old name | New name |
| --- | --- |
| `ACCOUNT_ID` | `AccountAddressPrefix` |
| `ACCOUNT_PUBLIC_KEY` | `AccountPublicKeyPrefix` |
| `NODE_PUBLIC` | `NodePublicKeyPrefix` |

## Parse an MPToken issuance ID

`mptoken.ParseMPTokenIssuanceID` decodes a 48-character hexadecimal issuance ID into the sequence number and the issuer's classic address. It runs offline.

```go
package main

import (
	"fmt"
	"log"

	"github.com/Bithomp/xrpl-go-api/mptoken"
)

func main() {
	const id = "006419063CEBEB49FC20032206CE0F203138BFC59F1AC578"

	sequence, issuer, err := mptoken.ParseMPTokenIssuanceID(id)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("Sequence:", sequence)
	fmt.Println("Issuer:", issuer)
}
```

Expected output

```text
Sequence: 6560006
Issuer: raZ3wTTKiMHn3BiStvz4ET9rbCHfU1DMak
```

## Monitors

Run these programs from a clone of this repository. They read the git-ignored `config/test.json`. You can reuse the TypeScript project's test configuration or start with these [public XRPL endpoints](https://xrpl.org/docs/tutorials/public-servers) and Xahau Mainnet.

```json
{
  "xrpl": {
    "connections": {
      "mainnet": [{"url": "wss://s1.ripple.com"}],
      "testnet": [{"url": "wss://s.altnet.rippletest.net:51233"}],
      "xahau": [{"url": "wss://xahau.network"}]
    }
  },
  "log": {"level": "warn"}
}
```

| Run from the repository root | Output |
| --- | --- |
| `go run ./internal/mainnet-monitor` | XRP balance at startup and every 10 ledger closes, plus the average close interval |
| `go run ./internal/mainnet-balances` | Ten accounts queried in parallel at startup and every 30 seconds, with batch duration |
| `go run ./internal/mainnet-subscriptions` | Ledger closes for two subscribers per XRPL Mainnet connection |
| `go run ./internal/xahau-subscriptions` | Ledger closes for two subscribers per Xahau connection |
| `go run ./internal/mainnet-transactions` | Ledger index and transaction hash for each validated transaction received |

The subscription monitors report the interval between local event arrivals for each subscriber. The first interval is `n/a`. The mainnet monitor calculates the average close interval from ledger timestamps and indexes since the first observed close.

Press **Ctrl+C** to stop. Reports go to stdout and JSON logs go to stderr. Set `log.level` to `debug`, `info`, or `warn` (default).

## Tests

Run the local tests from the repository root without contacting live ledgers.

```sh
go test -skip '^TestLiveLedgers$' ./...
go test -race -skip '^TestLiveLedgers$' ./...
```

With [`config/test.json`](#monitors) present, `go test ./...` also runs the XRPL Testnet and Xahau Mainnet smoke tests. Without the file, those tests skip. To run only the live checks, use the following command.

```sh
go test -count=1 -run '^TestLiveLedgers$' -v ./network
```
