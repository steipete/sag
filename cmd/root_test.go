package cmd

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

// keepArgs saves and restores os.Args for tests that mutate it.
func keepArgs(t *testing.T) func() {
	t.Helper()
	orig := make([]string, len(os.Args))
	copy(orig, os.Args)
	return func() { os.Args = orig }
}

func TestMaybeDefaultToSpeak_NoArgs(t *testing.T) {
	defer keepArgs(t)()
	os.Args = []string{"sag"}
	maybeDefaultToSpeak()
	if got := len(os.Args); got != 1 {
		t.Fatalf("expected args unchanged, got %v", os.Args)
	}
}

func TestMaybeDefaultToSpeak_HelpFlags(t *testing.T) {
	cases := [][]string{
		{"sag", "--help"},
		{"sag", "-h"},
	}
	for _, args := range cases {
		t.Run(args[1], func(t *testing.T) {
			defer keepArgs(t)()
			os.Args = append([]string(nil), args...)
			maybeDefaultToSpeak()
			if got := os.Args[1]; got != args[1] {
				t.Fatalf("help flag should remain first arg, got %q", got)
			}
		})
	}
}

func TestMaybeDefaultToSpeak_Builtins(t *testing.T) {
	cases := [][]string{
		{"sag", "help"},
		{"sag", "completion"},
	}
	for _, args := range cases {
		t.Run(args[1], func(t *testing.T) {
			defer keepArgs(t)()
			os.Args = append([]string(nil), args...)
			maybeDefaultToSpeak()
			if got := os.Args[1]; got != args[1] {
				t.Fatalf("builtin should remain first arg, got %q", got)
			}
		})
	}
}

func TestMaybeDefaultToSpeak_KnownSubcommand(t *testing.T) {
	defer keepArgs(t)()
	os.Args = []string{"sag", "voices"}
	maybeDefaultToSpeak()
	if got := os.Args[1]; got != "voices" {
		t.Fatalf("expected subcommand preserved, got %v", os.Args)
	}
}

func TestMaybeDefaultToSpeak_DefaultsToSpeak(t *testing.T) {
	defer keepArgs(t)()
	os.Args = []string{"sag", "Hello", "world"}
	maybeDefaultToSpeak()
	want := []string{"sag", "speak", "Hello", "world"}
	if len(os.Args) != len(want) {
		t.Fatalf("args length mismatch: got %v want %v", os.Args, want)
	}
	for i := range want {
		if os.Args[i] != want[i] {
			t.Fatalf("args mismatch at %d: got %q want %q (full %v)", i, os.Args[i], want[i], os.Args)
		}
	}
}

func TestMaybeDefaultToSpeak_StripsLeadingDoubleDash(t *testing.T) {
	t.Run("help after sentinel", func(t *testing.T) {
		defer keepArgs(t)()
		os.Args = []string{"sag", "--", "--help"}
		maybeDefaultToSpeak()
		if got := os.Args; len(got) != 2 || got[1] != "--help" {
			t.Fatalf("expected sentinel removed leaving help flag, got %v", got)
		}
	})

	t.Run("text after sentinel", func(t *testing.T) {
		defer keepArgs(t)()
		os.Args = []string{"sag", "--", "Hi"}
		maybeDefaultToSpeak()
		want := []string{"sag", "speak", "Hi"}
		if len(os.Args) != len(want) {
			t.Fatalf("args length mismatch: got %v want %v", os.Args, want)
		}
		for i := range want {
			if os.Args[i] != want[i] {
				t.Fatalf("args mismatch at %d: got %q want %q (full %v)", i, os.Args[i], want[i], os.Args)
			}
		}
	})
}

func TestExecuteHelp(t *testing.T) {
	defer keepArgs(t)()
	os.Args = []string{"sag", "--help"}
	resetRootCommandState()
	t.Cleanup(resetRootCommandState)
	Execute()
}

func TestMaybeDefaultToSpeak_PipedStdin(t *testing.T) {
	defer keepArgs(t)()

	// Replace stdin with a pipe (non-TTY)
	origStdin := os.Stdin
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("failed to create pipe: %v", err)
	}
	os.Stdin = r
	defer func() {
		os.Stdin = origStdin
		_ = w.Close()
		_ = r.Close()
	}()

	os.Args = []string{"sag"}
	maybeDefaultToSpeak()

	want := []string{"sag", "speak"}
	if len(os.Args) != len(want) {
		t.Fatalf("expected %v, got %v", want, os.Args)
	}
	for i := range want {
		if os.Args[i] != want[i] {
			t.Fatalf("args mismatch at %d: got %q want %q", i, os.Args[i], want[i])
		}
	}
}

func TestErrorsPrintUsageOnlyForInvalidFlags(t *testing.T) {
	for _, tc := range []struct {
		name      string
		args      []string
		wantUsage bool
	}{
		{"missing key", []string{"voices", "--limit", "1"}, false},
		{"unknown flag", []string{"voices", "--bogus"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resetRootCommandState()
			resetProviderEnv(t)
			t.Cleanup(resetRootCommandState)
			var out bytes.Buffer
			rootCmd.SetOut(&out)
			rootCmd.SetErr(&out)
			rootCmd.SetArgs(tc.args)
			if err := rootCmd.Execute(); err == nil {
				t.Fatal("expected an error")
			}
			if got := strings.Contains(out.String(), "Usage:"); got != tc.wantUsage {
				t.Fatalf("usage printed = %v, want %v:\n%s", got, tc.wantUsage, out.String())
			}
		})
	}
}
