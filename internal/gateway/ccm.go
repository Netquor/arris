package gateway

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/subtle"
	"errors"
)

// The firmware encrypts its captcha codes with sjcl's CCM mode, and neither the
// standard library nor x/crypto ships CCM. The wrapper below is the decryption
// half only: this client never needs to produce a ciphertext.

// ccmOpen decrypts ciphertext (which carries the tag at the end) in CCM mode.
// ad is the associated data, and tagLen is 16 for this firmware.
func ccmOpen(key, nonce, ad, ciphertext []byte, tagLen int) ([]byte, error) {
	if len(nonce) < 7 || len(nonce) > 13 {
		return nil, errors.New("ccm: nonce length must be 7 to 13 bytes")
	}
	if tagLen < 4 || tagLen > 16 || tagLen%2 != 0 {
		return nil, errors.New("ccm: tag length must be even and 4 to 16")
	}
	if len(ciphertext) < tagLen {
		return nil, errors.New("ccm: ciphertext shorter than the tag")
	}

	msg := ciphertext[:len(ciphertext)-tagLen]
	tag := ciphertext[len(ciphertext)-tagLen:]

	// L is the byte width of the length field, fixed by the nonce size.
	l := 15 - len(nonce)
	if l < 2 || l > 8 {
		return nil, errors.New("ccm: unusable length field")
	}
	if l < 8 && uint64(len(msg)) >= uint64(1)<<(8*uint(l)) {
		return nil, errors.New("ccm: message too long for this nonce")
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	// B0: flags, nonce, message length.
	b0 := make([]byte, 16)
	b0[0] = byte((tagLen-2)/2)<<3 | byte(l-1)
	if len(ad) > 0 {
		b0[0] |= 1 << 6
	}
	copy(b0[1:], nonce)
	for i := 0; i < l; i++ {
		b0[15-i] = byte(uint64(len(msg)) >> (8 * uint(i)))
	}

	mac := &ccmMAC{block: block}
	mac.write(b0)
	if len(ad) > 0 {
		mac.write(lengthEncoding(len(ad)))
		mac.write(ad)
		// Associated data is padded to a block boundary before the message
		// starts; without this the tag never matches.
		mac.pad()
	}

	// First counter block produces the tag mask; then the message blocks.
	ctr := make([]byte, 16)
	ctr[0] = byte(l - 1)
	copy(ctr[1:], nonce)

	// Plaintext is produced before the MAC can be checked, because the MAC
	// covers the plaintext. The result is discarded if the tag is wrong.
	plain := make([]byte, len(msg))
	stream := make([]byte, 16)
	for offset := 0; offset < len(msg); offset += 16 {
		incCounter(ctr, l)
		block.Encrypt(stream, ctr)
		n := min(16, len(msg)-offset)
		for i := 0; i < n; i++ {
			plain[offset+i] = msg[offset+i] ^ stream[i]
		}
	}
	mac.write(plain)

	// S_0 masks the MAC into the tag.
	zeroCtr := make([]byte, 16)
	zeroCtr[0] = byte(l - 1)
	copy(zeroCtr[1:], nonce)
	s0 := make([]byte, 16)
	block.Encrypt(s0, zeroCtr)

	sum := mac.sum()
	want := make([]byte, tagLen)
	for i := 0; i < tagLen; i++ {
		want[i] = sum[i] ^ s0[i]
	}
	if subtle.ConstantTimeCompare(want, tag) != 1 {
		return nil, errors.New("ccm: tag mismatch")
	}
	return plain, nil
}

// ccmMAC is the CBC-MAC half of CCM: state = E(state xor block), with the final
// partial block zero-padded.
type ccmMAC struct {
	block cipher.Block
	state [16]byte
	buf   [16]byte
	used  int
}

func (m *ccmMAC) write(p []byte) {
	for _, b := range p {
		m.buf[m.used] ^= b
		m.used++
		if m.used == 16 {
			m.flush()
		}
	}
}

func (m *ccmMAC) flush() {
	// CBC-MAC chains through the previous state: X_i = E(X_{i-1} xor M_i).
	for i := 0; i < 16; i++ {
		m.buf[i] ^= m.state[i]
	}
	m.block.Encrypt(m.state[:], m.buf[:])
	m.buf = [16]byte{}
	m.used = 0
}

func (m *ccmMAC) sum() []byte {
	if m.used > 0 {
		m.flush()
	}
	return m.state[:]
}

// pad closes the current block, zero-padded, without ending the MAC.
func (m *ccmMAC) pad() {
	if m.used > 0 {
		m.flush()
	}
}

// lengthEncoding is the CCM associated-data length prefix.
func lengthEncoding(n int) []byte {
	switch {
	case n < 0xFF00:
		return []byte{byte(n >> 8), byte(n)}
	case uint64(n) <= 0xFFFFFFFF:
		return []byte{0xFF, 0xFE, byte(n >> 24), byte(n >> 16), byte(n >> 8), byte(n)}
	default:
		out := []byte{0xFF, 0xFF}
		for i := 7; i >= 0; i-- {
			out = append(out, byte(uint64(n)>>(8*uint(i))))
		}
		return out
	}
}

// incCounter increments the low l bytes of a counter block.
func incCounter(ctr []byte, l int) {
	for i := 15; i > 15-l; i-- {
		ctr[i]++
		if ctr[i] != 0 {
			return
		}
	}
}
