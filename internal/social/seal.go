package social

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
)

// Sealer encrypts saved credentials with AES-256-GCM under ENCRYPTION_KEY.
// The chapter id and network are the associated data, so a sealed value
// opens only in the row it was sealed for.
type Sealer struct{ aead cipher.AEAD }

// sealVersion is the first byte of every sealed value, so a later key or
// format can be told apart.
const sealVersion = 1

// ErrOpen is a sealed value that does not open: the wrong key, the wrong
// row, or damaged bytes. It never says which.
var ErrOpen = errors.New("social: sealed credentials do not open with this ENCRYPTION_KEY")

// NewSealer takes the 32-byte key. A nil or empty key returns nil: social
// connections are off.
func NewSealer(key []byte) (*Sealer, error) {
	if len(key) == 0 {
		return nil, nil
	}
	if len(key) != 32 {
		return nil, fmt.Errorf("social: ENCRYPTION_KEY must be 32 bytes, not %d", len(key))
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Sealer{aead: aead}, nil
}

func associated(chapterID, network string) []byte {
	return []byte("beerme social credentials v1\x00" + chapterID + "\x00" + network)
}

// Seal encrypts plaintext for one chapter and network.
func (s *Sealer) Seal(plaintext []byte, chapterID, network string) ([]byte, error) {
	nonce := make([]byte, s.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	out := append([]byte{sealVersion}, nonce...)
	return s.aead.Seal(out, nonce, plaintext, associated(chapterID, network)), nil
}

// Open decrypts what Seal made for the same chapter and network.
func (s *Sealer) Open(sealed []byte, chapterID, network string) ([]byte, error) {
	n := s.aead.NonceSize()
	if len(sealed) < 1+n+s.aead.Overhead() || sealed[0] != sealVersion {
		return nil, ErrOpen
	}
	plain, err := s.aead.Open(nil, sealed[1:1+n], sealed[1+n:], associated(chapterID, network))
	if err != nil {
		return nil, ErrOpen
	}
	return plain, nil
}
