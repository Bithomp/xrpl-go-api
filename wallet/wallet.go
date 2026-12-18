package wallet

import (
	"github.com/Bithomp/xrpl-go-api/codec/addresscodec"
	"github.com/Bithomp/xrpl-go-api/crypto"
)

func Generate(algorithm string) (string, string, error) {
	seed, publicKey, _, err := crypto.GenerateKeyPair(algorithm)
	if err != nil {
		return "", "", err
	}

	// generate account id
	accountID := crypto.Sha256RipeMD160(publicKey)
	rAddress := addresscodec.EncodeAccountID(accountID)

	return seed, rAddress, nil
}
