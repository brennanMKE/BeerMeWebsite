package config

import "testing"

func TestListenAddr(t *testing.T) {
	for _, tc := range []struct{ listen, port, want string }{
		{"", "", "127.0.0.1:8090"},
		{"", "8141", "127.0.0.1:8141"},
		{"0.0.0.0:9000", "8141", "0.0.0.0:9000"},
	} {
		t.Setenv("LISTEN_ADDR", tc.listen)
		t.Setenv("PORT", tc.port)
		if got := listenAddr(); got != tc.want {
			t.Errorf("LISTEN_ADDR=%q PORT=%q: got %q, want %q", tc.listen, tc.port, got, tc.want)
		}
	}
}

func TestSocial(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres:///x")
	t.Setenv("COOKIE_KEY", "0123456789abcdef0123456789abcdef")
	t.Setenv("SOCIAL_DRY_RUN", "1")
	t.Setenv("SOCIAL_PAUSED", "")
	t.Setenv("ENCRYPTION_KEY", "")
	c, err := Load("")
	if err != nil || c.EncryptionKey != nil || !c.SocialDryRun || c.SocialPaused {
		t.Fatalf("no key: %+v %v", c, err)
	}
	t.Setenv("ENCRYPTION_KEY", "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff")
	if c, err := Load(""); err != nil || len(c.EncryptionKey) != 32 {
		t.Fatalf("key: %v %v", c.EncryptionKey, err)
	}
	for _, bad := range []string{"short", "zz112233445566778899aabbccddeeff00112233445566778899aabbccddeeff", "00112233445566778899aabbccddeeff"} {
		t.Setenv("ENCRYPTION_KEY", bad)
		if _, err := Load(""); err == nil {
			t.Errorf("ENCRYPTION_KEY %q accepted", bad)
		}
	}
}
