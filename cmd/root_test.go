package cmd

import (
	"bytes"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestRootArguments(t *testing.T) {
	for _, tc := range []struct {
		args, want []string
	}{
		{nil, nil},
		{[]string{"--help"}, []string{"--help"}},
		{[]string{"-h"}, []string{"--help"}},
		{[]string{"help"}, []string{"--help"}},
		{[]string{"completion"}, []string{"completion"}},
		{[]string{"voices"}, []string{"voices"}},
		{[]string{"Hello", "world"}, []string{"speak", "Hello", "world"}},
		{[]string{"--", "--help"}, []string{"--help"}},
		{[]string{"--", "Hi"}, []string{"speak", "Hi"}},
		{[]string{"speak", "--previous-text", "--", "--rate", "", "-h"}, []string{"speak", "--help"}},
		{[]string{"speak", "--", "--help"}, []string{"speak", "--", "--help"}},
		{[]string{"--provider", "local", "models"}, []string{"speak", "--provider", "local", "models"}},
		{[]string{"--provider", "local", "--", "-h"}, []string{"speak", "--provider", "local", "--", "-h"}},
		{[]string{"--previous-text=--help", "Hi"}, []string{"speak", "--previous-text=--help", "Hi"}},
		{[]string{"-oout.mp3", "voices"}, []string{"speak", "-oout.mp3", "voices"}},
		{[]string{"--provider", "local", "help", "voices"}, []string{"voices", "--help"}},
		{[]string{"--provider=local", "help", "tips"}, []string{"prompting", "--help"}},
		{[]string{"--provider", "local", "voices", "--help"}, []string{"voices", "--help"}},
		{[]string{"-h", "completion", "bash"}, []string{"completion", "bash", "--help"}},
		{[]string{"help", "--", "voices"}, []string{"voices", "--help"}},
		{[]string{"--provider", "local", "help", "--", "completion", "bash"}, []string{"completion", "bash", "--help"}},
		{[]string{"help", "completion", "zsh"}, []string{"completion", "zsh", "--help"}},
		{[]string{"completion", "-h", "fish"}, []string{"completion", "fish", "--help"}},
		{[]string{"hello", "--output", "-h"}, []string{"speak", "--help"}},
		{[]string{"speak", "--rate", "invalid", "hi", "--help"}, []string{"speak", "--help"}},
		{[]string{"voices", "--limit", " ", "--bogus", "-h"}, []string{"voices", "--help"}},
	} {
		got, err := parseArgs(tc.args)
		if err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("%q: got %q, %v, want %q", tc.args, got, err, tc.want)
		}
	}
}

func TestDefaultToSpeakPipedStdin(t *testing.T) {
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

	got, err := parseArgs(nil)
	if err != nil || !slices.Equal(got, []string{"speak"}) {
		t.Fatalf("got %v, %v", got, err)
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
			if err := execute(tc.args); err == nil {
				t.Fatal("expected an error")
			}
			if got := strings.Contains(out.String(), "Usage:"); got != tc.wantUsage {
				t.Fatalf("usage printed = %v, want %v:\n%s", got, tc.wantUsage, out.String())
			}
		})
	}
}
