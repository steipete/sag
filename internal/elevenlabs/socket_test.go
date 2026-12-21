package elevenlabs

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

func TestStreamingInput(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	done := make(chan struct{})
	c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		defer close(done)
		if r.URL.Path != "/v1/text-to-speech/voice/stream-input" {
			t.Error(r.URL)
		}
		for k, want := range map[string]string{"model_id": "eleven_flash_v2_5", "language_code": "en", "output_format": "pcm_16000", "sync_alignment": "true", "enable_logging": "false", "enable_ssml_parsing": "true", "seed": "0", "inactivity_timeout": "60", "apply_text_normalization": "off"} {
			if got := r.URL.Query().Get(k); got != want {
				t.Errorf("%s=%s", k, got)
			}
		}
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer func() { _ = conn.CloseNow() }()
		var init struct {
			Text         string
			Settings     *VoiceSettings `json:"voice_settings"`
			Dictionaries []Locator      `json:"pronunciation_dictionary_locators"`
			Config       struct {
				Schedule []int `json:"chunk_length_schedule"`
			} `json:"generation_config"`
		}
		if err := wsjson.Read(ctx, conn, &init); err != nil || init.Text != " " || init.Settings == nil || init.Settings.Speed == nil || *init.Settings.Speed != 1.1 || len(init.Dictionaries) != 1 || init.Dictionaries[0].Version != "v" || len(init.Config.Schedule) != 2 {
			t.Error(init, err)
			return
		}
		for _, want := range []string{"First ", "Second ", ""} {
			var msg struct {
				Text  string
				Flush bool
			}
			if err := wsjson.Read(ctx, conn, &msg); err != nil || msg.Text != want || msg.Flush != (want != "") {
				t.Error(msg, err)
				return
			}
			if want == "First " {
				if err := conn.Write(ctx, websocket.MessageText, []byte(`{"audio":"","isFinal":false}`)); err != nil {
					t.Error(err)
					return
				}
			}
			frame := `{"audio":"YQ==","alignment":{"chars":["a"],"charStartTimesMs":[0],"charDurationsMs":[5]},"normalizedAlignment":null}`
			if want == "" {
				frame = `{"is_final":true}`
			}
			if err := conn.Write(ctx, websocket.MessageText, []byte(frame)); err != nil {
				t.Error(err)
				return
			}
		}
	})
	pr, pw := io.Pipe()
	defer func() { _ = pr.Close(); _ = pw.Close() }()
	seed, speed := uint32(0), 1.1
	var timing bytes.Buffer
	req := TTSRequest{ModelID: "eleven_flash_v2_5", LanguageCode: "en", OutputFormat: "pcm_16000", NoLogging: true, Seed: &seed, Timing: &timing, ApplyTextNormalization: "off", Dictionaries: []Locator{{"d", "v"}}, VoiceSettings: &VoiceSettings{Speed: &speed}}
	body, err := c.StreamInput(ctx, "voice", req, pr, SocketOptions{Inactivity: 60, Schedule: []int{100, 250}, SSML: true, Flush: true})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = body.Close() }()
	if _, err := io.WriteString(pw, "First\n"); err != nil {
		t.Fatal(err)
	}
	// A reader that buffers stdin until EOF would stall here.
	first := make([]byte, 1)
	if _, err := io.ReadFull(body, first); err != nil || string(first) != "a" {
		t.Fatal(err)
	}
	if _, err := io.WriteString(pw, "Second"); err != nil {
		t.Fatal(err)
	}
	_ = pw.Close()
	last, err := io.ReadAll(body)
	if err != nil || string(last) != "a" || strings.Count(timing.String(), "charDurationsMs") != 2 || strings.Contains(timing.String(), "audio") {
		t.Fatal(string(last), timing.String(), err)
	}
	<-done
}

func TestSocketFailures(t *testing.T) {
	for _, frame := range []string{"", `{"audio":"!!!"}`, `{"message":"test-secret","error":"invalid_voice"}`, `{}`} {
		c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
			conn, err := websocket.Accept(w, r, nil)
			if err != nil {
				t.Error(err)
				return
			}
			defer func() { _ = conn.CloseNow() }()
			for range 3 {
				_, _, _ = conn.Read(r.Context())
			}
			if frame != "" {
				_ = conn.Write(r.Context(), websocket.MessageText, []byte(frame))
			}
		})
		body, err := c.StreamInput(t.Context(), "id", TTSRequest{}, strings.NewReader("one"), SocketOptions{})
		if err != nil {
			t.Fatal(err)
		}
		_, err = io.ReadAll(body)
		_ = body.Close()
		if err == nil || strings.Contains(err.Error(), "test-secret") {
			t.Fatal(frame, err)
		}
	}
	c := fixture(t, func(w http.ResponseWriter, r *http.Request) { http.Error(w, `{"detail":{"code":"bad_input"}}`, 400) })
	if _, err := c.StreamInput(t.Context(), "id", TTSRequest{}, strings.NewReader("hi"), SocketOptions{}); err == nil || !strings.Contains(err.Error(), "bad_input") {
		t.Fatal(err)
	}
}

func TestSocketCancellation(t *testing.T) {
	c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer func() { _ = conn.CloseNow() }()
		for {
			if _, _, err := conn.Read(r.Context()); err != nil {
				return
			}
		}
	})
	ctx, cancel := context.WithCancel(t.Context())
	body, err := c.StreamInput(ctx, "id", TTSRequest{}, strings.NewReader("one"), SocketOptions{})
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	cancel()
	_, err = io.ReadAll(body)
	_ = body.Close()
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestSocketFinalRequiresAudioAndCompleteInput(t *testing.T) {
	for _, early := range []bool{false, true} {
		c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
			conn, err := websocket.Accept(w, r, nil)
			if err != nil {
				t.Error(err)
				return
			}
			defer func() { _ = conn.CloseNow() }()
			if _, _, err := conn.Read(r.Context()); err != nil {
				t.Error(err)
				return
			}
			if early {
				_ = conn.Write(r.Context(), websocket.MessageText, []byte(`{"audio":"YQ=="}`))
			} else {
				for range 2 {
					if _, _, err := conn.Read(r.Context()); err != nil {
						t.Error(err)
						return
					}
				}
			}
			_ = conn.Write(r.Context(), websocket.MessageText, []byte(`{"isFinal":true}`))
		})
		input, writer := io.Pipe()
		var src io.Reader = strings.NewReader("hello")
		want := "empty audio"
		if early {
			src = input
			want = "before input ended"
		}
		body, err := c.StreamInput(t.Context(), "id", TTSRequest{}, src, SocketOptions{})
		if err != nil {
			t.Fatal(err)
		}
		_, err = io.ReadAll(body)
		_ = writer.Close()
		_ = input.Close()
		_ = body.Close()
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatal(early, err)
		}
	}
}
