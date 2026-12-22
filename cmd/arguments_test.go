package cmd

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

func TestArgumentSafety(t *testing.T) {
	for _, tc := range []struct {
		name          string
		args          []string
		wantErr, help string
	}{
		{"global help", []string{"--provider", "local", "help", "voices"}, "", "sag voices"},
		{"empty output", []string{"speak", "--provider", "local", "--voice-id", "demo", "--output", "", "hello"}, "--output", ""},
		{"help as output", []string{"speak", "--provider", "local", "--voice-id", "demo", "--output", "--help", "hello"}, "", "sag speak"},
		{"flag as output", []string{"speak", "--provider", "local", "--voice-id", "demo", "--output", "--no-play", "hello"}, "--output", ""},
		{"empty voice", []string{"speak", "--provider", "local", "--voice", "", "--output", "silent.mp3", "hello"}, "--voice", ""},
		{"literal topic", []string{"help", "--", "--help"}, "unknown help topic", ""},
		{"bad topic", []string{"--provider", "local", "help", "missing"}, "unknown help topic", ""},
		{"blank positional", []string{"--provider", "local", "-o", "silent.mp3", "hello", "  "}, "blank", ""},
		{"implicit output", []string{"--provider", "local", "-o", "-v", "hello"}, "--output", ""},
		{"empty input", []string{"speak", "--provider", "local", "--voice-id", "demo", "--input-file", "", "hello"}, "--input-file", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			t.Setenv("SAG_PLAYER", "")
			defer stubPlay(t, func(b []byte) { t.Errorf("unexpected playback of %d bytes", len(b)) })()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				t.Errorf("unexpected request %s", r.URL.Path)
				if r.URL.Path == "/audio/voices" {
					_, _ = io.WriteString(w, `{"default_voice":"demo","voices":[{"id":"demo"}]}`)
					return
				}
				w.Header().Set("Content-Type", "audio/mpeg")
				_, _ = io.WriteString(w, "synthetic")
			}))
			defer srv.Close()
			files := []string{"--help", "--no-play", "silent.mp3"}
			for _, path := range files {
				if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			out, err := executeFixture(t, srv.URL, tc.args...)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Errorf("want error naming %s, got %v", tc.wantErr, err)
				}
			} else if err != nil || !strings.Contains(out, "Usage:\n  "+tc.help) {
				t.Errorf("want help for %s, got %q, %v", tc.help, out, err)
			}
			for _, path := range files {
				if data, err := os.ReadFile(path); err != nil || string(data) != "original" {
					t.Errorf("%s changed to %q, %v", path, data, err)
				}
			}
		})
	}
}

// Exercise raw operands before pflag converts numbers, durations and lists.
func TestRegisteredArguments(t *testing.T) {
	rootCmd.InitDefaultHelpCmd()
	rootCmd.InitDefaultCompletionCmd()
	var commands, options, checks int
	var walk func(*cobra.Command)
	walk = func(cmd *cobra.Command) {
		commands++
		cmd.InitDefaultHelpFlag()
		path := strings.Fields(cmd.CommandPath())[1:]
		wantHelp := append(slices.Clone(path), "--help")
		if cmd.Name() == "help" {
			wantHelp = []string{"--help"}
		}
		names := map[string]*pflag.Flag{}
		cmd.Flags().VisitAll(func(f *pflag.Flag) {
			names["--"+f.Name] = f
			if f.Shorthand != "" {
				names["-"+f.Shorthand] = f
			}
		})
		check := func(wantErr string, help bool, args ...string) {
			checks++
			input := slices.Concat(path, args)
			got, err := parseArgs(input)
			if wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), wantErr) {
					t.Fatalf("%q: want error containing %q, got %q, %v", input, wantErr, got, err)
				}
			} else if err != nil || (help || cmd.Name() == "help") != slices.Equal(got, wantHelp) {
				t.Fatalf("%q: want help=%v, got %q, %v", input, help, got, err)
			}
		}
		for _, blank := range []string{"", " \t\n"} {
			check("blank", false, blank)
			check("blank", false, "--", blank)
			check("", true, blank, "-h")
		}
		for name, f := range names {
			want := "--" + f.Name + " needs a value"
			if f.Name != "base-url" {
				check(want, false, name+"=")
			}
			check("", true, name+"=", "--help")
			check("", true, name, "-h")
			if f.NoOptDefVal != "" {
				continue
			}
			options++
			check(want, false, name)
			check(want, false, name, " \t")
			check(want, false, name+"= ")
			check(want, false, name, "--unknown-flag")
			check(want, false, name, "--jsn=true")
			if f.Name == "base-url" {
				check("", false, name, "")
				check("", false, name+"=")
			} else {
				check(want, false, name, "")
				check(want, false, name, "", name, "valid")
			}
			for _, value := range []string{"-1.5", "-1001234567", "- first item", "-foo bar", "-5d", "-a\n-b", "--note=first\nsecond", "-", "--"} {
				check("", false, name, value)
			}
			for other := range names {
				if other == "-h" || other == "--help" {
					check("", true, name, other)
				} else {
					check(want, false, name, other)
				}
				check(want, false, name, other+"=x")
				check(want, false, name, other+"=x\ny")
				check("", false, name+"="+other)
			}
		}
		for _, child := range slices.Clone(cmd.Commands()) {
			walk(child)
		}
	}
	walk(rootCmd)
	t.Logf("%d commands, %d value option spellings including inherited flags, %d checks", commands, options, checks)
}
