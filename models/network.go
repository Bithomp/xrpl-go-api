package models

// NetworkID identifies an XRP Ledger or Xahau network.
type NetworkID uint16

const (
	NetworkXRPLMainnet   NetworkID = 0
	NetworkXRPLTestnet   NetworkID = 1
	NetworkXRPLDevnet    NetworkID = 2
	NetworkXRPLAMMDevnet NetworkID = 25 // Discontinued.
	NetworkXahauMainnet  NetworkID = 21337
	NetworkXahauTestnet  NetworkID = 21338
	NetworkXahauJSHooks  NetworkID = 31338
)

// NetworkXRPL and NetworkXahau refer to their respective mainnets.
const (
	NetworkXRPL  = NetworkXRPLMainnet
	NetworkXahau = NetworkXahauMainnet
)

// IsXahau reports whether the ID identifies Xahau Mainnet, Testnet, or JSHooks Testnet.
func (network NetworkID) IsXahau() bool {
	switch network {
	case NetworkXahauMainnet, NetworkXahauTestnet, NetworkXahauJSHooks:
		return true
	default:
		return false
	}
}
