package gateway

import (
	"crypto/pbkdf2"
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

// The vector was captured from the gateway: purecaptcha_txt.php?pwd=<pwd>
// answered with the hex blob, and the page named the salt and nonce. The
// correct code decrypts to four characters.
const (
	captchaPwd   = "1795851981177"
	captchaSalt  = "0e86a93b65dab25d"
	captchaNonce = "a0c09d82961c5480"
	captchaHex   = "a630c0e3fbbd49cbbfc17084c789283d97c0a99f"
	captchaWant  = "ZL2N"
)

// captchaKey mirrors the page: sjcl's defaults, 1000 iterations and 128 bits.
func captchaKey(t *testing.T, pwd string) []byte {
	t.Helper()
	salt, err := hex.DecodeString(captchaSalt)
	if err != nil {
		t.Fatal(err)
	}
	key, err := pbkdf2.Key(sha256.New, pwd, salt, 1000, 16)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func TestCaptchaDecrypt(t *testing.T) {
	nonce, err := hex.DecodeString(captchaNonce)
	if err != nil {
		t.Fatal(err)
	}
	blob, err := hex.DecodeString(captchaHex)
	if err != nil {
		t.Fatal(err)
	}

	plain, err := ccmOpen(captchaKey(t, captchaPwd), nonce, []byte("ARRIS"), blob, 16)
	if err != nil {
		t.Fatalf("ccmOpen: %v", err)
	}
	if string(plain) != captchaWant {
		t.Fatalf("got %q, want %q", plain, captchaWant)
	}
}

func TestCaptchaDecryptRejectsBadTag(t *testing.T) {
	nonce, _ := hex.DecodeString(captchaNonce)
	blob, _ := hex.DecodeString(captchaHex)
	blob[len(blob)-1] ^= 0xFF

	if _, err := ccmOpen(captchaKey(t, captchaPwd), nonce, []byte("ARRIS"), blob, 16); err == nil {
		t.Fatal("tampered tag was accepted")
	}
}
