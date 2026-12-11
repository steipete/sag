package cmd

import (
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
	// Local mode must not read any hosted provider's credential file.
	t.Setenv("ELEVENLABS_API_KEY_FILE", filepath.Join(t.TempDir(), "missing"))
	t.Setenv("SIXTYDB_API_KEY_FILE", filepath.Join(t.TempDir(), "missing"))
	t.Setenv("OPENAI_API_KEY_FILE", filepath.Join(t.TempDir(), "missing"))
	t.Setenv("DEEPGRAM_API_KEY_FILE", filepath.Join(t.TempDir(), "missing"))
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
	rootCmd.SetArgs([]string{"--provider", "local", "--base-url", server.URL + "/v1", "speak", "--voice-id", "af_heart", "--speed", "1.2", "--no-stream", "--output", output, "synthetic", "local", "text"})
	if err := rootCmd.Execute(); err != nil {
		t.Fatal(err)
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
