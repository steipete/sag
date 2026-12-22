package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/steipete/sag/internal/elevenlabs"
)

func executeFixture(t *testing.T, url string, args ...string) (string, error) {
	t.Helper()
	resetRootCommandState()
	resetProviderEnv(t)
	t.Cleanup(resetRootCommandState)
	t.Setenv("SAG_TIMEOUT", "")
	cfg.APIKey = "test"
	cfg.BaseURL = url
	var out bytes.Buffer
	rootCmd.SetOut(&out)
	rootCmd.SetErr(io.Discard)
	err := execute(args)
	return out.String(), err
}

func TestCatalogCommands(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		payload := map[string]string{
			"/v1/models":                     `[{"model_id":"new_voice","can_do_text_to_speech":true,"maximum_text_length_per_request":54321,"languages":[{"language_id":"yue"}]}]`,
			"/v1/voices/test":                `{"voice_id":"test","description":"detail"}`,
			"/v1/user/subscription":          `{"character_count":10,"character_limit":20,"next_invoice":{"unused":1}}`,
			"/v1/pronunciation-dictionaries": `{"pronunciation_dictionaries":[{"id":"id","name":"words","latest_version_id":"version"}]}`,
			"/v1/audio-effects/catalog":      `{"filter_presets":[]}`,
		}[r.URL.Path]
		if payload == "" {
			t.Error(r.URL)
		}
		_, _ = io.WriteString(w, payload)
	}))
	defer srv.Close()
	for _, tc := range []struct{ args, want string }{
		{"voices --details test", "detail"}, {"quota", `"character_count":10`}, {"models", "54321"}, {"dictionaries", "words"}, {"effects", "filter_presets"},
	} {
		out, err := executeFixture(t, srv.URL, strings.Fields(tc.args)...)
		if err != nil || !strings.Contains(out, tc.want) || strings.Contains(out, "unused") {
			t.Fatal(tc.args, out, err)
		}
	}
}

func TestSpeechOptions(t *testing.T) {
	var req elevenlabs.TTSRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			_, _ = io.WriteString(w, `[{"model_id":"eleven_v4","can_do_text_to_speech":true,"maximum_text_length_per_request":100000,"languages":[{"language_id":"fil"}]}]`)
			return
		}
		if r.URL.Path != "/v1/text-to-speech/g/with-timestamps" || r.URL.Query().Get("output_format") != "wav_44100" || r.URL.Query().Has("optimize_streaming_latency") {
			t.Error(r.URL)
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
		}
		_, _ = io.WriteString(w, `{"audio_base64":"UklGRg==","alignment":{"characters":["a"]}}`)
	}))
	defer srv.Close()
	output := filepath.Join(t.TempDir(), "speech.wav")
	timing := output + ".jsonl"
	_, err := executeFixture(t, srv.URL, "speak", "--voice-id", "g", "--model-id", "eleven_v4", "--lang", "FIL", "--stability", "0.43", "--similarity", "0", "--clone-strength", "0", "--latency-tier", "3", "--previous-text", "--note=first item\n- second item", "--pan", "-0.5", "--next-request-id", "a", "--next-request-id", "b", "--dictionary", "terms:v2", "--dictionary", "names", "--environment", "hall", "--send-level", "0", "--timestamps", timing, "-o", output, "a")
	if err != nil {
		t.Fatal(err)
	}
	if req.LanguageCode != "fil" || req.VoiceSettings == nil || req.VoiceSettings.Speed != nil || req.VoiceSettings.CloneStrength == nil || req.PreviousText != "--note=first item\n- second item" || len(req.NextIDs) != 2 || len(req.Dictionaries) != 2 || req.Dictionaries[0].Version != "v2" || req.Effects == nil || req.Effects.Pan != -0.5 || req.Effects.Send == nil || *req.Effects.Send != 0 {
		t.Fatalf("%+v", req)
	}
	if data, err := os.ReadFile(output); err != nil || string(data) != "RIFF" {
		t.Fatal(string(data), err)
	}
	if data, err := os.ReadFile(timing); err != nil || !bytes.Contains(data, []byte("characters")) {
		t.Fatal(string(data), err)
	}
}

func TestRejectSpeechOptions(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			t.Errorf("unexpected synthesis %v", r.URL)
		}
		_, _ = io.WriteString(w, `[{"model_id":"eleven_v3","can_do_text_to_speech":true,"can_use_style":false,"can_use_speaker_boost":false,"languages":[{"language_id":"en"}],"maximum_text_length_per_request":5000}]`)
	}))
	defer srv.Close()
	for _, tc := range []struct{ flags, want string }{
		{"--model-id eleven_flash_v2_5 --speed 0.65", "0.7"}, {"--model-id eleven_multilingual_v2 --rate 211", "0.7"}, {"--model-id eleven_flash_v2 --speed NaN", "0.7"}, {"--speed 1.1", "speed"}, {"--rate 200", "speed"}, {"--similarity 0.5", "similarity"}, {"--model-id eleven_v4 --speed 1", "speed"},
		{"--style 0.1", "support style"}, {"--speaker-boost", "support speaker boost"}, {"--lang abc", "language abc"}, {"--dictionary d:", "dictionary"}, {"--dictionary a --dictionary b --dictionary c --dictionary d", "at most"},
		{"--previous-request-id a", "stitching"}, {"--model-id eleven_v4 --next-request-id a --next-text b", "choose text"}, {"--model-id eleven_v4 --no-logging --previous-request-id a", "stitching"},
		{"--clone-strength 1", "professional"}, {"--model-id eleven_v4 --clone-strength 2", "0..1"}, {"--distance 2", "distance"}, {"--environment room --format pcm_16000", "stereo"}, {"--pan -0.5 --format ulaw_8000", "stereo"}, {"--send-level 0", "environment"},
		{"--websocket --model-id eleven_v4", "HTTP"}, {"--websocket --format wav_48000", "streaming"}, {"--websocket --dictionary d", "VERSION"}, {"--flush", "require --websocket"}, {"--websocket --chunk-schedule 30,60", "50..500"}, {"--websocket --auto-mode --chunk-schedule 100", "disables"}, {"--websocket --next-text hi", "require HTTP"}, {"--websocket --inactivity-timeout 181", "1..180"},
		{"--stability NaN", "stability"}, {"--latency-tier 5", "latency-tier"}, {"--provider local --websocket", "support --websocket"},
	} {
		args := append([]string{"speak", "--voice-id", "id", "-o", filepath.Join(t.TempDir(), "file.mp3"), "hello"}, strings.Fields(tc.flags)...)
		_, err := executeFixture(t, srv.URL, args...)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v", tc.flags, err)
		}
	}
	_, err := executeFixture(t, srv.URL, "speak", "--voice-id", "id", "-o", "never.mp3", strings.Repeat("語", 5001))
	if err == nil || !strings.Contains(err.Error(), "got 5001") {
		t.Fatal(err)
	}
}

func TestProtectTimingAndInput(t *testing.T) {
	path := filepath.Join(t.TempDir(), "source")
	if err := os.WriteFile(path, []byte("preserve"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"--timestamps", path}, {"-f", path, "--websocket"}, {"--timestamps", path + ".new", "-o", path + ".new"}} {
		_, err := executeFixture(t, "http://127.0.0.1:1", append([]string{"speak", "--voice-id", "g", "-o", path, "hi"}, args...)...)
		if err == nil || (!strings.Contains(err.Error(), "different paths") && !strings.Contains(err.Error(), "timestamp file")) {
			t.Fatal(args, err)
		}
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "preserve" {
		t.Fatal(err)
	}
}

func TestVoiceFilterBeforeLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/voices" || r.URL.Query().Get("page_size") != "100" {
			t.Error(r.URL)
		}
		_, _ = io.WriteString(w, `{"voices":[{"voice_id":"a","name":"first"},{"voice_id":"b","name":"second","labels":{"accent":"irish"}}]}`)
	}))
	defer srv.Close()
	restore, read := captureStdout(t)
	defer restore()
	_, err := executeFixture(t, srv.URL, "voices", "--search", "s", "--label", "accent=irish", "--limit", "1")
	if err != nil || !strings.Contains(read(), "second") {
		t.Fatal(err)
	}
}

func TestWebSocketRedirectedSourceIsProtected(t *testing.T) {
	path := filepath.Join(t.TempDir(), "source")
	if err := os.WriteFile(path, []byte("preserve"), 0600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdin
	os.Stdin = f
	defer func() { os.Stdin = old; _ = f.Close() }()
	_, err = executeFixture(t, "http://127.0.0.1:1", "speak", "--voice-id", "g", "-o", path, "--websocket")
	if err == nil || !strings.Contains(err.Error(), "different paths") {
		t.Fatal(err)
	}
}

func TestKeepOutputOnFailedStart(t *testing.T) {
	file := filepath.Join(t.TempDir(), "take.mp3")
	if err := os.WriteFile(file, []byte("previous"), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := streamAndPlay(t.Context(), speakOptions{outputPath: file, elevenOptions: elevenOptions{websocket: true}}, func(context.Context) (io.ReadCloser, error) {
		return failedStream{errors.New("empty WebSocket input")}, nil
	})
	data, readErr := os.ReadFile(file)
	if err == nil || readErr != nil || string(data) != "previous" {
		t.Fatal(err, readErr, string(data))
	}
}

func TestCatalogUnavailableDoesNotBlockSynthesis(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			http.Error(w, "catalog unavailable", 500)
			return
		}
		_, _ = io.WriteString(w, "audio")
	}))
	defer srv.Close()
	_, err := executeFixture(t, srv.URL, "speak", "--voice-id", "g", "--lang", "en", "-o", filepath.Join(t.TempDir(), "speech.mp3"), "hello")
	if err != nil {
		t.Fatal(err)
	}
}

func TestWebSocketStagesUntilGenerationSucceeds(t *testing.T) {
	for _, fail := range []bool{true, false} {
		dir := t.TempDir()
		file := filepath.Join(dir, "take.mp3")
		if err := os.WriteFile(file, []byte("previous"), 0600); err != nil {
			t.Fatal(err)
		}
		check := func(want string) {
			t.Helper()
			data, err := os.ReadFile(file)
			if err != nil || string(data) != want {
				t.Errorf("got %q %v, want %q", data, err, want)
			}
		}
		original := playToSpeakers
		playToSpeakers = func(_ context.Context, reader io.Reader) error {
			if _, err := io.Copy(io.Discard, reader); err != nil {
				return err
			}
			check("previous")
			if fail {
				return errors.New("player failed")
			}
			return nil
		}
		opts := speakOptions{play: true, outputPath: file, elevenOptions: elevenOptions{websocket: true}}
		_, err := streamAndPlay(t.Context(), opts, func(context.Context) (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("new")), nil })
		playToSpeakers = original
		if (err != nil) != fail {
			t.Fatal(err)
		}
		if fail {
			check("previous")
		} else {
			check("new")
		}
		if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
			t.Fatal(entries, err)
		}
	}
}

func TestOpusPlayerSelection(t *testing.T) {
	if !hasOggOpus("'Oggf' = Ogg\n data_formats: 'opus' 'flac'") || hasOggOpus("'Oggf' = Ogg\n data_formats: 'flac'\n 'CAF' = 'opus'") {
		t.Fatal("incorrect Core Audio capability")
	}
	t.Setenv("SAG_PLAYER", "oto")
	if canPlayOpus(t.Context(), "auto") || canPlayOpus(t.Context(), "oto") {
		t.Fatal("oto cannot decode Opus")
	}
	supported := false
	if runtime.GOOS == "darwin" {
		formats, _ := exec.CommandContext(t.Context(), "/usr/bin/afconvert", "-hf").CombinedOutput()
		supported = hasOggOpus(string(formats))
	}
	t.Setenv("SAG_PLAYER", "")
	for _, player := range []string{"afplay", "auto"} {
		if canPlayOpus(t.Context(), player) != supported {
			t.Fatal(player)
		}
	}
}

func TestWebSocketChecksOutputBeforeOpening(t *testing.T) {
	dir := t.TempDir()
	called := false
	stream := func(context.Context) (io.ReadCloser, error) {
		called = true
		return nil, errors.New("handshake failed")
	}
	opts := speakOptions{outputPath: dir, elevenOptions: elevenOptions{websocket: true}}
	if _, err := streamAndPlay(t.Context(), opts, stream); err == nil || called {
		t.Errorf("invalid destination opened socket: %t, err=%v", called, err)
	}
	opts.outputPath = filepath.Join(dir, "audio.mp3")
	if _, err := streamAndPlay(t.Context(), opts, stream); err == nil || !called {
		t.Fatal("missing handshake failure")
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) > 0 {
		t.Fatal(files, err)
	}
}

func TestReadOnlySocketDestination(t *testing.T) {
	path := filepath.Join(t.TempDir(), "protected.mp3")
	if err := os.WriteFile(path, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0400); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(path, 0600) }()
	f, err := stageAudioOutput(path, recordingOptions{})
	if err == nil {
		_ = f.Close()
		t.Fatal("accepted a read-only recording")
	}
}

func TestBufferedPlaybackFailureKeepsAudioAndTimings(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"audio_base64":"YQ==","alignment":{"characters":["a"]}}`)
	}))
	defer srv.Close()
	play := playToSpeakers
	defer func() { playToSpeakers = play }()
	audio := existingRecording(t)
	timing := audio + ".jsonl"
	playToSpeakers = func(context.Context, io.Reader) error {
		checkRecording(t, audio, "a")
		return errors.New("playback failed")
	}
	_, err := executeFixture(t, srv.URL, "speak", "--voice-id", "id", "--no-stream", "-o", audio, "--play", "--timestamps", timing, "a")
	if err == nil || !strings.Contains(err.Error(), "playback failed") {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(timing); err != nil || !bytes.Contains(data, []byte("characters")) {
		t.Fatal(err)
	}
}

func TestMultilingualV2LegacyLanguageHint(t *testing.T) {
	cmd, opts := newSpeakTestCommand(t)
	var warnings bytes.Buffer
	cmd.SetErr(&warnings)
	if err := cmd.Flags().Set("lang", "en"); err != nil {
		t.Fatal(err)
	}
	req, err := buildElevenLabsTTSRequest(cmd, *opts, "speech")
	if err != nil || req.LanguageCode != "" || !strings.Contains(warnings.String(), "--lang") {
		t.Fatal(err, req.LanguageCode, warnings.String())
	}
}

func TestUnspecifiedCapabilitiesAllowSynthesis(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			_, _ = io.WriteString(w, `[{"model_id":"next","can_do_text_to_speech":true}]`)
			return
		}
		_, _ = io.WriteString(w, "audio")
	}))
	defer srv.Close()
	_, err := executeFixture(t, srv.URL, "speak", "--voice-id", "id", "--model-id", "next", "--style", "0.2", "--speaker-boost", "-o", filepath.Join(t.TempDir(), "speech.mp3"), "hi")
	if err != nil {
		t.Fatal(err)
	}
	out, err := executeFixture(t, srv.URL, "models")
	if err != nil || strings.Count(out, "unknown") != 3 {
		t.Fatal(err, out)
	}
}

func TestWAVFileCopiesConversionBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/text-to-speech/id" || r.URL.Query().Get("output_format") != "wav_24000" {
			t.Error(r.URL)
		}
		w.Header().Set("Content-Type", "audio/wav")
		_, _ = io.WriteString(w, "RIFF")
		w.(http.Flusher).Flush()
		_, _ = io.WriteString(w, "body")
	}))
	defer srv.Close()
	out := filepath.Join(t.TempDir(), "speech.wav")
	restore, read := captureStderr(t)
	defer restore()
	_, err := executeFixture(t, srv.URL, "speak", "--voice-id", "id", "--format", "wav_24000", "--metrics", "-o", out, "hi")
	if err != nil {
		t.Fatal(err)
	}
	if got := read(); !strings.Contains(got, "stream=true") {
		t.Fatalf("expected incremental copy, got %s", got)
	}
	if data, err := os.ReadFile(out); err != nil || string(data) != "RIFFbody" {
		t.Fatal(string(data), err)
	}
}

func TestStagedOutputPreservesModeAndDetectsReplacement(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix mode bits")
	}
	for _, replace := range []bool{false, true} {
		dir := t.TempDir()
		path := filepath.Join(dir, "take.mp3")
		if err := os.WriteFile(path, []byte("old"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, 0640); err != nil {
			t.Fatal(err)
		}
		opts := speakOptions{outputPath: path}
		_, err := streamAndPlay(t.Context(), opts, func(context.Context) (io.ReadCloser, error) {
			if replace {
				if err := os.Rename(path, path+".bak"); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte("concurrent"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			return io.NopCloser(strings.NewReader("new")), nil
		})
		if replace {
			data, readErr := os.ReadFile(path)
			if err == nil || readErr != nil || string(data) != "concurrent" {
				t.Fatal(err, readErr, string(data))
			}
		} else {
			info, statErr := os.Stat(path)
			if err != nil || statErr != nil || info.Mode().Perm() != 0640 {
				t.Fatal(err, statErr, info)
			}
		}
	}
}

func TestStagedOutputKeepsExistingFileIdentity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "speech.mp3")
	if err := os.WriteFile(path, []byte("old recording"), 0600); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = streamAndPlay(t.Context(), speakOptions{outputPath: path}, func(context.Context) (io.ReadCloser, error) {
		return io.NopCloser(strings.NewReader("new")), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(path)
	if err != nil || !os.SameFile(before, after) {
		t.Fatal("replaced original inode and access controls", err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "new" {
		t.Fatal(string(b), err)
	}
}

func TestStagedOutputKeepsRecordingOnPublishError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audio.mp3")
	s, err := stageAudioOutput(path, recordingOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.WriteString("generated"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("other"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.finish(t.Context(), nil); err == nil || !strings.Contains(err.Error(), s.Name()) {
		t.Fatalf("missing recovery path: %v", err)
	}
	for name, want := range map[string]string{path: "other", s.Name(): "generated"} {
		if data, err := os.ReadFile(name); err != nil || string(data) != want {
			t.Fatal(err, string(data))
		}
	}
}
