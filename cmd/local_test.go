package cmd

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/steipete/sag/internal/localtts"
)

func TestLocalCommandSavesSpeechWithoutReadingHostedCredentials(t *testing.T) {
	resetProviderEnv(t)
	resetRootCommandState()
	t.Cleanup(resetRootCommandState)
	// Neither invalid hosted credential file may be read in local mode.
	t.Setenv("ELEVENLABS_API_KEY_FILE", filepath.Join(t.TempDir(), "missing"))
	t.Setenv("SIXTYDB_API_KEY_FILE", filepath.Join(t.TempDir(), "missing"))
	var payload localtts.Request
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/audio/speech" {
			t.Errorf("unexpected request %s", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "audio/mpeg")
		_, _ = io.WriteString(w, "synthetic-audio")
	}))
	defer server.Close()
	output := filepath.Join(t.TempDir(), "speech.mp3")
	var stderr bytes.Buffer
	rootCmd.SetErr(&stderr)
	rootCmd.SetArgs([]string{"--provider", "local", "--base-url", server.URL + "/v1", "speak", "--voice-id", "af_heart", "--speed", "1.2", "--no-stream", "--format", "mp3_44100_128", "--output", output, "synthetic", "local", "text"})
	if err := rootCmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stderr.String(), "sample rate and bitrate") {
		t.Fatalf("missing MP3 encoding warning: %s", stderr.String())
	}
	data, err := os.ReadFile(output)
	if err != nil || string(data) != "synthetic-audio" {
		t.Fatalf("output %q: %v", data, err)
	}
	if payload.Model != "kokoro" || payload.Input != "synthetic local text" || payload.Speed != 1.2 || payload.ResponseFormat != "mp3" {
		t.Fatalf("payload %+v", payload)
	}
}

func TestLocalOptionsRejectHostedControls(t *testing.T) {
	resetProviderEnv(t)
	resetRootCommandState()
	t.Cleanup(resetRootCommandState)
	speak, _, _ := rootCmd.Find([]string{"speak"})
	if err := speak.Flags().Set("seed", "42"); err != nil {
		t.Fatal(err)
	}
	if err := prepareLocalOptions(speak, &speakOptions{}); err == nil || !strings.Contains(err.Error(), "--seed") {
		t.Fatalf("got %v", err)
	}
}

func TestLocalPreviewCannotUseHostedVoiceCache(t *testing.T) {
	resetProviderEnv(t)
	resetRootCommandState()
	t.Cleanup(resetRootCommandState)
	rootCmd.SetArgs([]string{"--provider", "local", "voices", "--try", "--limit", "1"})
	if err := rootCmd.Execute(); err == nil || !strings.Contains(err.Error(), "previews are not supported") {
		t.Fatalf("got %v", err)
	}
}

func TestLocalCatalogAndDefault(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/audio/voices":
			_, _ = io.WriteString(w, `{"default_voice":"af_heart","voices":[{"id":"af_alloy"},{"id":"af_heart"},{"id":"af_nova"}]}`)
		case "/v1/audio/speech":
			var request localtts.Request
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request.Voice != "af_heart" {
				t.Errorf("expected runtime default, got %+v, %v", request, err)
			}
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = io.WriteString(w, "audio")
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer server.Close()
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"default", []string{"speak", "-o", filepath.Join(t.TempDir(), "out.mp3"), "Test."}, ""},
		{"rank before limit", []string{"voices", "--search", "af_", "--query", "nova", "--limit", "1"}, "af_nova"},
		{"unknown name", []string{"speak", "-v", "missing", "-o", filepath.Join(t.TempDir(), "bad.mp3"), "Test."}, "sag voices --provider local"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resetRootCommandState()
			t.Cleanup(resetRootCommandState)
			rootCmd.SetArgs(append(tc.args, "--provider", "local", "--base-url", server.URL+"/v1"))
			var stderr bytes.Buffer
			restore, read := captureStdout(t)
			defer restore()
			rootCmd.SetErr(&stderr)
			err := rootCmd.Execute()
			out := read()
			if tc.name == "unknown name" {
				if err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(stderr.String(), "Usage:") {
					t.Fatalf("unexpected diagnostic: %v, %s", err, stderr.String())
				}
			} else if err != nil || !strings.Contains(out, tc.want) {
				t.Fatalf("output %q, error %v", out, err)
			}
		})
	}
}

func TestLocalInterruptedStreamPreservesOutput(t *testing.T) {
	resetRootCommandState()
	t.Cleanup(resetRootCommandState)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		w.Header().Set("Content-Length", "100")
		_, _ = io.WriteString(w, "partial")
	}))
	defer server.Close()
	dir := t.TempDir()
	output := filepath.Join(dir, "speech.mp3")
	if err := os.WriteFile(output, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	rootCmd.SetArgs([]string{"speak", "--provider", "local", "--base-url", server.URL, "--voice-id", "af_heart", "-o", output, "Test."})
	if err := rootCmd.Execute(); err == nil || !strings.Contains(err.Error(), "interrupted") {
		t.Errorf("unexpected error: %v", err)
	}
	if got, err := os.ReadFile(output); err != nil || string(got) != "original" {
		t.Fatalf("original replaced: %q, %v", got, err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 1 {
		t.Fatalf("unexpected files: %v, %v", files, err)
	}
}

func TestLocalInvalidOptionsBeforeVoiceLookup(t *testing.T) {
	for _, tc := range []struct{ flag, value, want string }{
		{"--output", "test.flac", "MP3"},
		{"--output", "test.wav", "MP3"},
		{"--format", "pcm_24000", "MP3"},
		{"--speed", "NaN", "speed"},
	} {
		t.Run(tc.value, func(t *testing.T) {
			resetRootCommandState()
			t.Cleanup(resetRootCommandState)
			rootCmd.SetArgs([]string{"speak", "--provider", "local", "--base-url", "http://127.0.0.1:0", tc.flag, tc.value, "Test."})
			if err := rootCmd.Execute(); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected %s, got %v", tc.want, err)
			}
		})
	}
}

func TestLocalStreamThroughSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "recording.mp3")
	link := filepath.Join(dir, "current.mp3")
	if err := os.WriteFile(target, []byte("previous"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Base(target), link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	for _, interrupted := range []bool{true, false} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "audio/mpeg")
			if interrupted {
				w.Header().Set("Content-Length", "100")
			}
			_, _ = io.WriteString(w, "new")
		}))
		_, err := executeFixture(t, server.URL, "speak", "--provider", "local", "--voice-id", "af_heart", "-o", link, "Test.")
		server.Close()
		want := "new"
		if interrupted {
			want = "previous"
		}
		if (err != nil) != interrupted {
			t.Fatalf("interrupted=%v, got %v", interrupted, err)
		}
		if got, err := os.ReadFile(target); err != nil || string(got) != want {
			t.Fatalf("recording %q, expected %q: %v", got, want, err)
		}
		if _, err := os.Readlink(link); err != nil {
			t.Fatal(err)
		}
	}
}
