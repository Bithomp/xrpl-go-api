# xrpl-go-api

This Go library aims for feature parity with [Bithomp/xrpl-api](https://github.com/Bithomp/xrpl-api), including local signing and submission. For each port, compare the TypeScript implementation and tests. Expose idiomatic Go APIs, cover defaults and edge cases in Go tests and document intentional differences.

## Where changes belong

- `models` owns ledger entities, flags, value formats and conversions. Preserve exact amounts and meaningful distinctions between absent, zero and empty values, such as a missing signer list versus an empty one.
- `methods` owns command requests, options, response envelopes, results and the `Requester` interface. Reuse model types for ledger data. Keep transport dependencies in `network`.
- Expose ledger operations on `network.Client` with `context.Context` first. Follow `methods/account_info.go` and `network/commands.go` for request preparation, endpoint overrides and response normalization. Preserve typed errors so callers can inspect them with `errors.Is` or `errors.AsType`.
- Use `codec/addresscodec` and `codec/xaddress` for new address work. Keep the deprecated `address_codec` API compatible throughout v0.x.
- Check protocol changes against both XRP Ledger (XRP) and Xahau (XAH). Compare `config/xrpl_definitions.json` and `config/xahau_definitions.json` for serialization changes. Test network-specific behavior explicitly.

## WebSocket reliability

- Isolate each client's endpoints and state. Keep failover on the intended network and respect explicit endpoint selection. Apply rate limits and overload backoff per endpoint.
- Honor caller cancellation and deadlines during queueing, rate limiting, I/O and retries. Use `requestRead` only for read-only commands. Limit read retries to transient failures within the original deadline.
- Keep one reader and serialize writes per socket. Bound queues and in-flight requests. Use unique request IDs per connection. Remove pending entries on completion, cancellation, timeout or disconnect. Ignore late and duplicate replies.
- Share each stream or account subscription until its last local subscriber leaves. Keep the ledger stream active for `ledgerClosed` on every connection and restore subscriptions after reconnecting.
- Give each subscriber a bounded channel. Send without blocking and drop new events only for subscribers whose buffers are full. Document this behavior. Keep slow subscribers and logging from delaying replies.
- For request path changes, measure throughput and latency before and after under the same concurrent load. Report the workload and results.

## Signing and submission

- Check network and signing inputs before signing locally. Use the network's serialization rules and established cryptographic libraries. Keep seeds and private keys out of requests, logs and committed fixtures. Use certificate-verified TLS in production.
- Submit only to the intended network. Report acknowledgement and validated outcome separately. A missing reply or timeout leaves the outcome unknown. Look up the signed transaction hash on that network before retrying. A single missing lookup cannot establish failure. Never automatically sign a replacement while the original outcome is unknown.
- Use signing and serialization fixtures for both ledgers. Restrict live submission tests to test networks.

## Verification

Use the Go version in `go.mod` as the minimum. Format changed Go files with `gofmt`. Run focused tests first, then run these checks from the repository root for Go changes.

```sh
go vet ./...
go test -skip '^TestLiveLedgers$' ./...
# Also run for transport or concurrency changes
go test -race -skip '^TestLiveLedgers$' ./...
```

- Use `internal/testledger` for local WebSocket tests. Cover relevant failures including concurrent replies, cancellation, missing or late replies, throttling, reconnects and overlapping subscriptions.
- Unfiltered `go test ./...` and `go test -race ./...` include live smoke tests when the git-ignored `config/test.json` exists. To run just those tests, use `go test -count=1 -run '^TestLiveLedgers$' -v ./network`. Keep local configuration private.
- `make test` and `make race` format the whole module first. `make lint` also applies fixes. Prefer direct Go commands when unrelated edits are present.
- Update Go documentation and README examples for public API changes. Review the diff, run `git diff --check` and report any failed or skipped checks.
