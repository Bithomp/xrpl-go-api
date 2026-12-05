module github.com/Bithomp/xrpl-go-api

go 1.26.0

require (
	github.com/decred/dcrd/dcrec/secp256k1/v4 v4.4.1
	github.com/gorilla/websocket v1.5.3
	golang.org/x/crypto v0.58.0
	golang.org/x/time v0.16.0
)

retract v0.0.10 // Has unnecessary terminal log
