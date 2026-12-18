package addresscodec

import (
	"github.com/Bithomp/xrpl-go-api/codec/xaddress"
	"github.com/Bithomp/xrpl-go-api/crypto"
)

// ClassicAddressToXAddress returns an empty string if the address cannot be decoded.
func ClassicAddressToXAddress(address string, tag *uint32, test bool) string {
	accountID, err := DecodeAccountID(address)
	if err != nil {
		return ""
	}
	return EncodeXAddress(accountID, tag, test)
}

// NodePublicToXAddress returns an empty string if the node public key is invalid.
func NodePublicToXAddress(nodePublic string, tag *uint32, test bool) string {
	key, err := DecodeNodePublic(nodePublic)
	if err != nil {
		return ""
	}
	return EncodeXAddress(crypto.Sha256RipeMD160(key), tag, test)
}

// EncodeXAddress encodes an account ID and optional destination tag.
func EncodeXAddress(accountID []byte, tag *uint32, test bool) string {
	return xaddress.Encode(accountID, tag, test)
}

// XAddressToClassicAddress returns the classic address, optional tag and test
// network flag. An empty address indicates a decoding failure.
func XAddressToClassicAddress(address string) (string, *uint32, bool) {
	accountID, tag, test, err := xaddress.Decode(address)
	if err != nil {
		return "", nil, false
	}
	return EncodeAccountID(accountID), tag, test
}
