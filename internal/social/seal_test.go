package social

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func key(b byte) []byte { return bytes.Repeat([]byte{b}, 32) }

func TestSealRoundTrip(t *testing.T) {
	s, err := NewSealer(key(7))
	if err != nil || s == nil {
		t.Fatal(err)
	}
	secret := []byte(`{"secret":"abcd-efgh-ijkl-mnop"}`)
	a, _ := s.Seal(secret, "location-1", "bluesky")
	b, _ := s.Seal(secret, "location-1", "bluesky")
	if bytes.Equal(a, b) {
		t.Error("two seals of the same value are equal: the nonce is not random")
	}
	if bytes.Contains(a, []byte("abcd-efgh")) {
		t.Error("the sealed value contains the plaintext")
	}
	got, err := s.Open(a, "location-1", "bluesky")
	if err != nil || !bytes.Equal(got, secret) {
		t.Fatalf("Open = %q, %v", got, err)
	}
}

func TestSealWrongKey(t *testing.T) {
	s, _ := NewSealer(key(7))
	other, _ := NewSealer(key(8))
	sealed, _ := s.Seal([]byte("token"), "c", "mastodon")
	if _, err := other.Open(sealed, "c", "mastodon"); !errors.Is(err, ErrOpen) {
		t.Errorf("wrong key: %v", err)
	}
	if strings.Contains(ErrOpen.Error(), "token") {
		t.Error("the error names the secret")
	}
	// Damaged or truncated values do not open either.
	bad := bytes.Clone(sealed)
	bad[len(bad)-1] ^= 1
	for _, v := range [][]byte{bad, sealed[:10], nil, append([]byte{9}, sealed[1:]...)} {
		if _, err := s.Open(v, "c", "mastodon"); !errors.Is(err, ErrOpen) {
			t.Errorf("damaged value opened: %v", err)
		}
	}
}

// The location and network are bound in: a value copied to another row does
// not open there.
func TestSealAssociatedData(t *testing.T) {
	s, _ := NewSealer(key(7))
	sealed, _ := s.Seal([]byte("app-password"), "location-1", "bluesky")
	for _, row := range [][2]string{{"location-2", "bluesky"}, {"location-1", "mastodon"}, {"location-1bluesky", ""}} {
		if _, err := s.Open(sealed, row[0], row[1]); !errors.Is(err, ErrOpen) {
			t.Errorf("opened for %v: %v", row, err)
		}
	}
}

func TestNewSealer(t *testing.T) {
	if s, err := NewSealer(nil); s != nil || err != nil {
		t.Errorf("no key = %v, %v; want off", s, err)
	}
	if _, err := NewSealer(make([]byte, 16)); err == nil {
		t.Error("a 16-byte key was accepted")
	}
}
