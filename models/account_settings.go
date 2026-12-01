package models

import "encoding/hex"

// AccountSettingsOptions selects the network used to interpret account flags.
type AccountSettingsOptions struct {
	Network NetworkID // Defaults to NetworkXRPLMainnet.
}

// AccountSettings contains the decoded settings of an AccountRoot. A nil
// network-specific flag is unavailable on the selected network. Blackholed is
// reported only with known signer lists.
type AccountSettings struct {
	PasswordSpent                bool     `json:"passwordSpent"`
	RequireDestTag               bool     `json:"requireDestTag"`
	RequireAuth                  bool     `json:"requireAuth"`
	DisallowXRP                  bool     `json:"disallowXRP"`
	DisableMaster                bool     `json:"disableMaster"`
	NoFreeze                     bool     `json:"noFreeze"`
	GlobalFreeze                 bool     `json:"globalFreeze"`
	DefaultRipple                bool     `json:"defaultRipple"`
	DepositAuth                  bool     `json:"depositAuth"`
	DisallowIncomingNFTokenOffer bool     `json:"disallowIncomingNFTokenOffer"`
	DisallowIncomingCheck        bool     `json:"disallowIncomingCheck"`
	DisallowIncomingPayChan      bool     `json:"disallowIncomingPayChan"`
	DisallowIncomingTrustline    bool     `json:"disallowIncomingTrustline"`
	AllowTrustLineClawback       bool     `json:"allowTrustLineClawback"`
	AllowTrustLineLocking        *bool    `json:"allowTrustLineLocking,omitempty"`
	TSHCollect                   *bool    `json:"tshCollect,omitempty"`
	URITokenIssuer               *bool    `json:"uriTokenIssuer,omitempty"`
	DisallowIncomingRemit        *bool    `json:"disallowIncomingRemit,omitempty"`
	Blackholed                   *bool    `json:"blackholed,omitempty"`
	EnableTransactionIDTracking  bool     `json:"enableTransactionIDTracking"`
	EmailHash                    string   `json:"emailHash,omitempty"`
	MessageKey                   string   `json:"messageKey,omitempty"`
	Domain                       string   `json:"domain,omitempty"`
	TransferRate                 *float64 `json:"transferRate,omitempty"`
	TickSize                     *uint8   `json:"tickSize,omitempty"`
	RegularKey                   string   `json:"regularKey,omitempty"`
	NFTokenMinter                string   `json:"nftokenMinter,omitempty"`
	WalletLocator                string   `json:"walletLocator,omitempty"`
}

const (
	accountRootFlagPasswordSpent                uint32 = 0x00010000
	accountRootFlagRequireDestTag               uint32 = 0x00020000
	accountRootFlagRequireAuth                  uint32 = 0x00040000
	accountRootFlagDisallowXRP                  uint32 = 0x00080000
	accountRootFlagDisableMaster                uint32 = 0x00100000
	accountRootFlagNoFreeze                     uint32 = 0x00200000
	accountRootFlagGlobalFreeze                 uint32 = 0x00400000
	accountRootFlagDefaultRipple                uint32 = 0x00800000
	accountRootFlagDepositAuth                  uint32 = 0x01000000
	accountRootFlagDisallowIncomingNFTokenOffer uint32 = 0x04000000
	accountRootFlagDisallowIncomingCheck        uint32 = 0x08000000
	accountRootFlagDisallowIncomingPayChan      uint32 = 0x10000000
	accountRootFlagDisallowIncomingTrustline    uint32 = 0x20000000

	xrplAccountRootFlagAllowTrustLineLocking  uint32 = 0x40000000
	xrplAccountRootFlagAllowTrustLineClawback uint32 = 0x80000000

	xahauAccountRootFlagAllowTrustLineClawback uint32 = 0x00001000
	xahauAccountRootFlagTSHCollect             uint32 = 0x02000000
	xahauAccountRootFlagURITokenIssuer         uint32 = 0x40000000
	xahauAccountRootFlagDisallowIncomingRemit  uint32 = 0x80000000

	transferRateScale = 1_000_000_000
)

// GetSettings decodes all flags for the selected network and any optional account fields.
func (data *AccountData) GetSettings(options AccountSettingsOptions) AccountSettings {
	flags := data.Flags

	settings := AccountSettings{
		PasswordSpent:                HasFlag(flags, accountRootFlagPasswordSpent),
		RequireDestTag:               HasFlag(flags, accountRootFlagRequireDestTag),
		RequireAuth:                  HasFlag(flags, accountRootFlagRequireAuth),
		DisallowXRP:                  HasFlag(flags, accountRootFlagDisallowXRP),
		DisableMaster:                HasFlag(flags, accountRootFlagDisableMaster),
		NoFreeze:                     HasFlag(flags, accountRootFlagNoFreeze),
		GlobalFreeze:                 HasFlag(flags, accountRootFlagGlobalFreeze),
		DefaultRipple:                HasFlag(flags, accountRootFlagDefaultRipple),
		DepositAuth:                  HasFlag(flags, accountRootFlagDepositAuth),
		DisallowIncomingNFTokenOffer: HasFlag(flags, accountRootFlagDisallowIncomingNFTokenOffer),
		DisallowIncomingCheck:        HasFlag(flags, accountRootFlagDisallowIncomingCheck),
		DisallowIncomingPayChan:      HasFlag(flags, accountRootFlagDisallowIncomingPayChan),
		DisallowIncomingTrustline:    HasFlag(flags, accountRootFlagDisallowIncomingTrustline),
		EnableTransactionIDTracking:  data.AccountTxnID != "",
		EmailHash:                    data.EmailHash,
		MessageKey:                   data.MessageKey,
		RegularKey:                   data.RegularKey,
		NFTokenMinter:                data.NFTokenMinter,
		WalletLocator:                data.WalletLocator,
	}
	if options.Network.IsXahau() {
		settings.TSHCollect = new(HasFlag(flags, xahauAccountRootFlagTSHCollect))
		settings.URITokenIssuer = new(HasFlag(flags, xahauAccountRootFlagURITokenIssuer))
		settings.DisallowIncomingRemit = new(HasFlag(flags, xahauAccountRootFlagDisallowIncomingRemit))
		settings.AllowTrustLineClawback = HasFlag(flags, xahauAccountRootFlagAllowTrustLineClawback)
	} else {
		settings.AllowTrustLineLocking = new(HasFlag(flags, xrplAccountRootFlagAllowTrustLineLocking))
		settings.AllowTrustLineClawback = HasFlag(flags, xrplAccountRootFlagAllowTrustLineClawback)
	}

	if data.SignerLists != nil {
		blackholed := len(data.SignerLists) == 0 && settings.DisableMaster && isBlackholeAddress(data.RegularKey)
		settings.Blackholed = &blackholed
	}
	if domain, err := hex.DecodeString(data.Domain); err == nil {
		settings.Domain = string(domain)
	}
	if data.TransferRate != nil {
		settings.TransferRate = new(float64(*data.TransferRate) / transferRateScale)
	}
	if data.TickSize != nil {
		settings.TickSize = new(*data.TickSize)
	}
	return settings
}
