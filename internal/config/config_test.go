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
