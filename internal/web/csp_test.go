package web

import (
	"crypto/sha256"
	"encoding/base64"
	"os"
	"strings"
	"testing"
	"testing/fstest"
)

// TestCSPInlineScript allows the shell's theme script by its hash, and only
// that: the page data's JSON script is not run, so it needs none.
func TestCSPInlineScript(t *testing.T) {
	js := `try{document.documentElement.dataset.theme='dark'}catch(e){}`
	shell := `<html><head><script>` + js + `</script><!--ssr-head--></head><body>` +
		`<script id="page-data" type="application/json">{}</script></body></html>`
	s := &Server{Dist: fstest.MapFS{"index.html": {Data: []byte(shell)}}}
	sum := sha256.Sum256([]byte(js))
	want := "script-src 'self' 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "';"
	if got := s.csp(); !strings.Contains(got, want) {
		t.Fatalf("csp = %q, want %q", got, want)
	}

	if got := (&Server{Dist: fstest.MapFS{}}).csp(); !strings.Contains(got, "script-src 'self';") {
		t.Fatalf("placeholder csp = %q", got)
	}
}

// TestShellThemeScript checks web/index.html still has the one bare inline
// script the CSP hashes, so the theme applies before paint.
func TestShellThemeScript(t *testing.T) {
	b, err := os.ReadFile("../../web/index.html")
	if err != nil {
		t.Skip(err)
	}
	if n := len(inlineScriptHashes(b)); n != 1 {
		t.Fatalf("web/index.html has %d bare inline scripts, want 1 (the theme script)", n)
	}
}
