package models

import "slices"

// AccountZero is the address for the all-zero account ID.
const AccountZero = "rrrrrrrrrrrrrrrrrrrrrhoLvTp"

// BlackholeAccounts lists the known blackhole addresses used by account settings.
var BlackholeAccounts = []string{
	AccountZero,
	"rrrrrrrrrrrrrrrrrrrrBZbvji",
	"rrrrrrrrrrrrrrrrrNAMEtxvNvQ",
	"rrrrrrrrrrrrrrrrrrrn5RM1rHd",
}

func isBlackholeAddress(account string) bool {
	return slices.Contains(BlackholeAccounts, account)
}
