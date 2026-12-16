package models

import "testing"

func TestIsBlackholed(t *testing.T) {
	const (
		blackholeNaN  = "rrrrrrrrrrrrrrrrrrrrBZbvji"
		blackholeName = "rrrrrrrrrrrrrrrrrNAMEtxvNvQ"
		blackhole     = "rrrrrrrrrrrrrrrrrrrn5RM1rHd"
		regularKey    = "r9PfV3sQpKLWxccdg3HL2FXKxGW2orAcLE"
		firstSigner   = "rsA2LpzuawewSBQXkiju3YQTMzW13pAAdW"
		secondSigner  = "raKEEVSGnKSD9Zyvxu4z6Pqpm4ABH8FS6n"
	)
	blackholeSigners := []SignerEntry{
		{SignerEntry: SignerEntryData{Account: AccountZero, SignerWeight: 1}},
		{SignerEntry: SignerEntryData{Account: blackholeNaN, SignerWeight: 1}},
		{SignerEntry: SignerEntryData{Account: blackholeName, SignerWeight: 1}},
		{SignerEntry: SignerEntryData{Account: blackhole, SignerWeight: 1}},
	}
	availableSigners := []SignerEntry{
		{SignerEntry: SignerEntryData{Account: firstSigner, SignerWeight: 2}},
		{SignerEntry: SignerEntryData{Account: secondSigner, SignerWeight: 1}},
	}
	mixedSigners := append(blackholeSigners, availableSigners...)
	belowQuorum := SignerList{SignerQuorum: 4, SignerEntries: mixedSigners}
	atQuorum := SignerList{SignerQuorum: 3, SignerEntries: mixedSigners}
	aboveQuorum := SignerList{SignerQuorum: 2, SignerEntries: mixedSigners}
	allBlackhole := SignerList{SignerQuorum: 1, SignerEntries: blackholeSigners}
	allAvailable := SignerList{SignerQuorum: 3, SignerEntries: availableSigners}
	wideQuorum := SignerList{
		SignerQuorum: 65536,
		SignerEntries: []SignerEntry{
			{SignerEntry: SignerEntryData{Account: firstSigner, SignerWeight: 65535}},
			{SignerEntry: SignerEntryData{Account: secondSigner, SignerWeight: 1}},
		},
	}

	masterKeys := []struct {
		name     string
		flags    uint32
		disabled bool
	}{
		{"master enabled", accountRootFlagDefaultRipple, false},
		{"master disabled", accountRootFlagDefaultRipple | accountRootFlagDisableMaster, true},
	}
	regularKeys := []struct {
		name      string
		address   string
		blackhole bool
	}{
		{"regular key missing", "", false},
		{"regular key available", regularKey, false},
		{"regular key account zero", AccountZero, true},
		{"regular key account one", blackholeNaN, true},
		{"regular key NAME", blackholeName, true},
		{"regular key blackhole", blackhole, true},
	}
	signerLists := []struct {
		name         string
		lists        []SignerList
		blocksQuorum bool
	}{
		{"signer lists omitted", nil, false},
		{"signer lists empty", []SignerList{}, true},
		{"only blackhole signers", []SignerList{allBlackhole}, true},
		{"all signers available", []SignerList{allAvailable}, false},
		{"available weight below quorum", []SignerList{belowQuorum}, true},
		{"available weight equals quorum", []SignerList{atQuorum}, false},
		{"available weight above quorum", []SignerList{aboveQuorum}, false},
		{"no list reaches quorum", []SignerList{allBlackhole, belowQuorum}, true},
		{"first list reaches quorum", []SignerList{atQuorum, belowQuorum}, false},
		{"last list reaches quorum", []SignerList{belowQuorum, atQuorum}, false},
		{"quorum above maximum individual weight", []SignerList{wideQuorum}, false},
	}

	for _, master := range masterKeys {
		for _, key := range regularKeys {
			for _, signers := range signerLists {
				t.Run(master.name+"/"+key.name+"/"+signers.name, func(t *testing.T) {
					data := AccountData{Flags: master.flags, RegularKey: key.address, SignerLists: signers.lists}
					want := master.disabled && key.blackhole && signers.blocksQuorum
					if got := isBlackholed(&data); got != want {
						t.Errorf("isBlackholed() = %t, want %t", got, want)
					}
				})
			}
		}
	}
}
