package cmd

import (
	"os"
	"path/filepath"
	"testing"
)

func TestElevenLabsKeyPrecedence(t *testing.T) {
	resetProviderEnv(t)
	file := func(name string) string {
		path := filepath.Join(t.TempDir(), "key")
		if err := os.WriteFile(path, []byte(name+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	cfg.APIKey = "flag"
	cfg.APIKeyFile = file("file")
	t.Setenv("ELEVENLABS_API_KEY_FILE", file("primary-file"))
	t.Setenv("SAG_API_KEY_FILE", file("fallback-file"))
	t.Setenv("ELEVENLABS_API_KEY", "primary")
	t.Setenv("SAG_API_KEY", "fallback")
	check := func(want string) {
		t.Helper()
		got, err := resolveElevenLabsKey()
		if err != nil || got != want {
			t.Fatalf("expected %s precedence, err=%v", want, err)
		}
	}
	check("flag")
	cfg.APIKey = ""
	check("file")
	cfg.APIKeyFile = ""
	check("primary-file")
	t.Setenv("ELEVENLABS_API_KEY_FILE", "")
	check("fallback-file")
	t.Setenv("SAG_API_KEY_FILE", "")
	check("primary")
	t.Setenv("ELEVENLABS_API_KEY", "")
	check("fallback")
	t.Setenv("SAG_API_KEY", "")
	check("")
	cfg.APIKeyFile = file("")
	if _, err := resolveElevenLabsKey(); err == nil {
		t.Fatal("accepted empty key file")
	}
}
