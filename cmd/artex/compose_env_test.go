package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The shared browser is opt-in through ARTEX_SHARED_BROWSER, which main reads
// from the container environment. Compose only hands a .env value to a service
// that names it, so both deployment files must pass it through to the artex
// service, and .env.example must document it; otherwise setting it in .env does
// nothing.
func TestComposePassesSharedBrowserEnv(t *testing.T) {
	root := filepath.Join("..", "..")
	vars := []string{"ARTEX_SHARED_BROWSER", "ARTEX_SHARED_BROWSER_LOCK_TIMEOUT"}
	for _, f := range []string{"docker-compose.yml", "docker-compose.ghcr.yml"} {
		raw, err := os.ReadFile(filepath.Join(root, f))
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range vars {
			want := v + ": ${" + v + ":-}"
			if !strings.Contains(string(raw), want) {
				t.Errorf("%s does not pass %s to the artex service (want %q)", f, v, want)
			}
		}
	}
	raw, err := os.ReadFile(filepath.Join(root, ".env.example"))
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range vars {
		if !strings.Contains(string(raw), v+"=") {
			t.Errorf(".env.example does not document %s", v)
		}
	}
}
