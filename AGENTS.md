# Project guidance

This is the Go counterpart to Bithomp/xrpl-api, the original TypeScript package. The Go implementation is incomplete. Its goal is full feature parity, including transaction signing and submission. Use the TypeScript implementation and tests as the reference for behavior and expose equivalent functionality through idiomatic Go APIs. [TypeScript repository](https://github.com/Bithomp/xrpl-api)

Support both XRP Ledger (XRPL, XRP) and Xahau (XAH). Check protocol assumptions and serialization definitions on both networks when porting a feature. Keep ledger operations available through the client, as in `client.GetAccountInfo`, and keep each client's endpoints and state isolated.

Keep ledger entities, value formats, and conversions in `models`. Keep network commands, request and response types, request options, and command interfaces in `methods`. Use model types inside method requests and results where they describe ledger data.

## Backend throughput and reliability

- Design for sustained high request volume from concurrent backend callers. Keep queues, in-flight requests, and subscription buffers bounded. Measure throughput and latency on transport changes that affect the request path.
- Correlate replies using unique request IDs per connection. Honor caller cancellation and request deadlines. Clean up pending requests on completion, timeout, or disconnect, and ignore late or duplicate replies.
- Handle server throttling and overload with per-endpoint rate limits and backoff. Restore active subscriptions after reconnecting. Retry read requests only within the caller's deadline.
- Support overlapping subscriptions from multiple callers. Share the server subscription for a stream or account until its last local subscriber leaves. Keep `ledgerClosed` active for every connection. Deliver events through buffered channels with nonblocking sends so a slow consumer cannot stall request replies or other subscribers. Document what happens when buffers fill.

## Transaction signing and submission

- Sign locally using the ledger's serialization rules and established cryptographic implementations. Keep seeds and private keys out of network requests, logs, and committed fixtures. Use TLS with certificate verification for production endpoints.
- Check the transaction's network and signing inputs before signing. Submit the signed transaction to the intended network and report submission acknowledgement and validated outcome separately.
- Treat a timeout or missing submission response as an unknown outcome. Look up the signed transaction's hash on the same network before deciding whether to retry. Keep automatic retry behavior safe against duplicate effects.

## Verification

- Use local WebSocket fixtures to cover concurrent requests, missed or late replies, throttling, reconnects, and overlapping subscriptions. Run `go test -race ./...` for transport and concurrency changes.
- Use signing and serialization fixtures for both ledgers when adding transaction support. Live smoke tests use the git-ignored `config/test.json` in the project root. Use test networks for tests that submit transactions.
