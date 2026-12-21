package cmd

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"strings"
	"testing"
)

func TestSpeakCommand_FlagsBuildRequestAndMetrics(t *testing.T) {
	t.Helper()
	resetProviderEnv(t)
	resetRootCommandState()

	const voiceID = "abc1234567890123"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			_, _ = w.Write([]byte(`[{"model_id":"eleven_multilingual_v2","can_do_text_to_speech":true,"can_use_style":true,"can_use_speaker_boost":true}]`))
			return
		}
		if !strings.Contains(r.URL.Path, "/v1/text-to-speech/") {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if path.Base(r.URL.Path) != voiceID {
			t.Fatalf("expected voice ID %q, got %q", voiceID, path.Base(r.URL.Path))
		}
		if got := r.URL.Query().Get("output_format"); got != "mp3_44100_128" {
			t.Fatalf("expected output_format query mp3_44100_128, got %q", got)
		}

		var got map[string]any
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatalf("decode body: %v", err)
		}

		if got["model_id"] != "eleven_multilingual_v2" {
			t.Fatalf("expected model_id eleven_multilingual_v2, got %v", got["model_id"])
		}
		if _, ok := got["output_format"]; ok {
			t.Fatalf("expected output_format to be omitted from body, got %v", got["output_format"])
		}
		if got["seed"] != float64(42) {
			t.Fatalf("expected seed 42, got %v", got["seed"])
		}
		if got["apply_text_normalization"] != "auto" {
			t.Fatalf("expected apply_text_normalization auto, got %v", got["apply_text_normalization"])
		}

		vs, ok := got["voice_settings"].(map[string]any)
		if !ok {
			t.Fatalf("expected voice_settings object, got %T", got["voice_settings"])
		}
		if vs["stability"] != 0.5 {
			t.Fatalf("expected stability 0.5, got %v", vs["stability"])
		}
		if vs["similarity_boost"] != 0.8 {
			t.Fatalf("expected similarity_boost 0.8, got %v", vs["similarity_boost"])
		}
		if vs["style"] != 0.1 {
			t.Fatalf("expected style 0.1, got %v", vs["style"])
		}
		if vs["use_speaker_boost"] != true {
			t.Fatalf("expected use_speaker_boost true, got %v", vs["use_speaker_boost"])
		}

		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("audio-bytes"))
	}))
	defer srv.Close()

	tmp := t.TempDir()
	outPath := tmp + "/out.mp3"

	restore, read := captureStderr(t)
	defer restore()

	rootCmd.SetArgs([]string{
		"--api-key", "testkey",
		"--base-url", srv.URL,
		"speak",
		"--voice-id", voiceID,
		"--stream=false",
		"--play=false",
		"--output", outPath,
		"--metrics",
		"--stability", "0.5",
		"--similarity-boost", "0.8",
		"--style", "0.1",
		"--speaker-boost",
		"--seed", "42",
		"--normalize", "auto",
		"--model-id", "eleven_multilingual_v2",
		"Hello world",
	})

	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("speak command failed: %v", err)
	}

	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("expected output file to be written: %v", err)
	}

	stderr := read()
	if !strings.Contains(stderr, "metrics: chars=") || !strings.Contains(stderr, "bytes=") || !strings.Contains(stderr, "dur=") {
		t.Fatalf("expected metrics output, got %q", stderr)
	}
	if !strings.Contains(stderr, "provider=elevenlabs") || !strings.Contains(stderr, "model=eleven_multilingual_v2") || !strings.Contains(stderr, "latencyTier=0") {
		t.Fatalf("expected provider-specific metrics output, got %q", stderr)
	}
}

func TestSpeakCommand_ExplicitFormatOverridesOutputExtension(t *testing.T) {
	t.Helper()
	resetProviderEnv(t)
	resetRootCommandState()

	const voiceID = "abc1234567890123"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/v1/text-to-speech/") {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if path.Base(r.URL.Path) != voiceID {
			t.Fatalf("expected voice ID %q, got %q", voiceID, path.Base(r.URL.Path))
		}
		if got := r.URL.Query().Get("output_format"); got != "mp3_44100_192" {
			t.Fatalf("expected explicit output_format query mp3_44100_192, got %q", got)
		}

		var got map[string]any
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if _, ok := got["output_format"]; ok {
			t.Fatalf("expected output_format to be omitted from body, got %v", got["output_format"])
		}

		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("audio-bytes"))
	}))
	defer srv.Close()

	tmp := t.TempDir()
	outPath := tmp + "/out.mp3"

	rootCmd.SetArgs([]string{
		"--api-key", "testkey",
		"--base-url", srv.URL,
		"speak",
		"--voice-id", voiceID,
		"--stream=false",
		"--play=false",
		"--output", outPath,
		"--format", "mp3_44100_192",
		"Hello world",
	})

	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("speak command failed: %v", err)
	}

	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("expected output file to be written: %v", err)
	}
}

func TestSpeakCommand_SixtyDBMetricsOmitElevenLabsModel(t *testing.T) {
	t.Helper()
	resetProviderEnv(t)
	resetRootCommandState()
	t.Setenv("SIXTYDB_API_KEY", "sd-key")

	const voiceID = "voice-001"
	audio := base64.StdEncoding.EncodeToString([]byte{0, 0, 1, 0})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/tts-synthesize" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		var got map[string]any
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if got["voice_id"] != voiceID || got["output_format"] != "wav" || got["sample_rate"] != float64(48000) {
			t.Fatalf("unexpected request body: %+v", got)
		}
		w.Header().Set("Content-Type", "application/x-ndjson")
		_, _ = w.Write([]byte(`{"result":{"audioContent":"` + audio + `"}}`))
	}))
	defer srv.Close()

	tmp := t.TempDir()
	outPath := tmp + "/out.wav"
	restore, read := captureStderr(t)
	defer restore()

	rootCmd.SetArgs([]string{
		"--base-url", srv.URL,
		"speak",
		"--voice-id", voiceID,
		"--stream=false",
		"--play=false",
		"--output", outPath,
		"--metrics",
		"Hello world",
	})

	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("speak command failed: %v", err)
	}

	stderr := read()
	if !strings.Contains(stderr, "provider=60db") {
		t.Fatalf("expected 60db provider in metrics, got %q", stderr)
	}
	if strings.Contains(stderr, "model=eleven_multilingual_v2") || strings.Contains(stderr, "latencyTier=") {
		t.Fatalf("expected 60db metrics to omit ElevenLabs metadata, got %q", stderr)
	}
}
