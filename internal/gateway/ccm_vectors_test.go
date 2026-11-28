package gateway

import (
	"encoding/hex"
	"testing"
)

// Reference vectors produced by OpenSSL's CCM (via node:crypto), covering
// 13-byte and 7-byte nonces, 8- and 16-byte tags, an empty associated-data
// field, and messages that do and do not end on a block boundary.
var ccmVectors = []struct {
	name   string
	key    string
	nonce  string
	ad     string
	plain  string
	tagLen int
	cipher string
}{
	{
		name:   "13-byte nonce, 16-byte tag, partial block",
		key:    "00112233445566778899aabbccddeeff",
		nonce:  "000102030405060708090a0b0c",
		ad:     "feed",
		plain:  "The quick brown fox jumps over",
		tagLen: 16,
		cipher: "261fc24fbdc47a15d36585d13451076f50adcd8a66b8e5cc0357f90c5d232d871bc60ec6987c8a8926f84422d472",
	},
	{
		name:   "7-byte nonce, 8-byte tag",
		key:    "2b7e151628aed2a6abf7158809cf4f3c",
		nonce:  "00000000000000",
		ad:     "a1b2c3d4e5f60718293a4b5c6d7e8f90a1",
		plain:  "short",
		tagLen: 8,
		cipher: "7d1ceb936537f7157cfdfd643b",
	},
	{
		name:   "no associated data, whole-block message",
		key:    "deadbeefdeadbeefdeadbeefdeadbeef",
		nonce:  "11223344556677",
		ad:     "",
		plain:  "exactly16bytes!!",
		tagLen: 16,
		cipher: "b47bbcbb7065db1c8422d642e21107d43ca4abccc076c4f799984241358a9ce9",
	},
}

func TestCCMVectors(t *testing.T) {
	for _, v := range ccmVectors {
		t.Run(v.name, func(t *testing.T) {
			key, _ := hex.DecodeString(v.key)
			nonce, _ := hex.DecodeString(v.nonce)
			ad, _ := hex.DecodeString(v.ad)
			cipher, _ := hex.DecodeString(v.cipher)

			got, err := ccmOpen(key, nonce, ad, cipher, v.tagLen)
			if err != nil {
				t.Fatalf("ccmOpen: %v", err)
			}
			if string(got) != v.plain {
				t.Fatalf("got %q, want %q", got, v.plain)
			}
		})
	}
}
