package elevenlabs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func fixture(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("xi-api-key") != "test-secret" {
			t.Error("missing authentication")
		}
		h(w, r)
	}))
	t.Cleanup(s.Close)
	return NewClient("test-secret", s.URL)
}

func TestCatalogs(t *testing.T) {
	c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.Header.Get("Accept") != "application/json" {
			t.Error("expected JSON GET")
		}
		var payload string
		q := r.URL.Query()
		switch r.URL.Path {
		case "/v2/voices":
			if q.Get("page_size") != "100" || q.Has("search") || q.Get("include_total_count") != "false" {
				t.Error(q)
			}
			if q.Get("next_page_token") == "a+b" {
				payload = `{"voices":[{"voice_id":"b","labels":{"language":"fil"}}]}`
			} else {
				payload = `{"voices":[{"voice_id":"a"}],"has_more":true,"next_page_token":"a+b"}`
			}
		case "/v1/shared-voices":
			if q.Get("page") != "2" || q.Get("page_size") != "10" || q.Get("search") != "A & B" {
				t.Error(q)
			}
			payload = `{"voices":[{"voice_id":"v","accent":"irish","use_case":"news","preview_url":"https://example.org/a"}],"has_more":true}`
		case "/v1/models":
			payload = `[{"model_id":"other"},{"model_id":"new","maximum_text_length_per_request":321,"max_characters_request_free_user":1,"can_do_text_to_speech":true,"can_use_style":true,"languages":[{"language_id":"fil"}]}]`
		case "/v1/user/subscription":
			payload = `{"character_count":23,"character_limit":456,"tier":"standard","next_character_count_reset_unix":1000,"next_invoice":{"amount":123}}`
		case "/v1/audio-effects/catalog":
			payload = `{"filter_presets":[{"filter_preset_id":"radio"}]}`
		case "/v1/pronunciation-dictionaries":
			if q.Get("include_archived") != "false" {
				t.Error("expected active dictionaries")
			}
			if q.Get("cursor") == "next" {
				payload = `{"pronunciation_dictionaries":[{"id":"d","name":"Terms","latest_version_id":"v"}]}`
			} else {
				payload = `{"has_more":true,"next_cursor":"next","pronunciation_dictionaries":[]}`
			}
		default:
			t.Error(r.URL.Path)
		}
		_, _ = io.WriteString(w, payload)
	})
	ctx := t.Context()
	voices, err := c.ListVoices(ctx)
	if err != nil || len(voices) != 2 || voices[1].Labels["language"] != "fil" {
		t.Fatal(voices, err)
	}
	shared, more, err := c.Library(ctx, "A & B", 2, 10)
	if err != nil || !more || len(shared) != 1 || shared[0].Labels["use_case"] != "news" || shared[0].VoiceID != "v" {
		t.Fatal(shared, err)
	}
	models, err := c.Models(ctx)
	if err != nil || len(models) != 1 || models[0].Limit != 321 || models[0].Languages[0].ID != "fil" {
		t.Fatal(models, err)
	}
	quota, err := c.Subscription(ctx)
	if err != nil || quota.Count != 23 || quota.Limit != 456 || quota.Reset == nil || *quota.Reset != 1000 {
		t.Fatal(quota, err)
	}
	effects, err := c.Effects(ctx)
	if err != nil || !bytes.Contains(effects, []byte("radio")) {
		t.Fatal(effects, err)
	}
	dicts, err := c.Dictionaries(ctx)
	if err != nil || len(dicts) != 1 || dicts[0].Version != "v" {
		t.Fatal(dicts, err)
	}
}

func TestFailedCatalogPages(t *testing.T) {
	for _, payload := range []string{`{`, `{}`, `{"voices":[],"has_more":true}`, `{"voices":[],"has_more":true,"next_page_token":"same"}`} {
		c := fixture(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, payload) })
		if _, err := c.ListVoices(t.Context()); err == nil {
			t.Errorf("accepted %s", payload)
		}
	}
}

func TestSpeechTiming(t *testing.T) {
	for _, format := range []string{"wav_24000", "pcm_48000", "mp3_44100_128", "future_codec"} {
		t.Run(format, func(t *testing.T) {
			c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
				want := "/v1/text-to-speech/g/stream/with-timestamps"
				if format == "wav_24000" {
					want = "/v1/text-to-speech/g/with-timestamps"
				}
				if r.Method != "POST" || r.URL.Path != want || r.Header.Get("Content-Type") != "application/json" {
					t.Error(r.URL)
				}
				q := r.URL.Query()
				if q.Get("enable_logging") != "false" || q.Get("output_format") != format || q.Has("optimize_streaming_latency") {
					t.Error(q)
				}
				w.Header().Set("Request-Id", "req")
				w.Header().Set("Character-Cost", "2")
				_, _ = io.WriteString(w, `{"audio_base64":"YQ==","alignment":{"characters":["a"],"character_start_times_seconds":[0],"character_end_times_seconds":[0.5]},"normalized_alignment":null}`)
				if strings.Contains(want, "stream") {
					_, _ = io.WriteString(w, `{"audio_base64":"Yg==","normalized_alignment":{"characters":["b"]}}`)
				}
			})
			var timing bytes.Buffer
			var h http.Header
			body, err := c.StreamTTS(t.Context(), "g", TTSRequest{OutputFormat: format, Timing: &timing, Headers: &h, NoLogging: true})
			if err != nil {
				t.Fatal(err)
			}
			audio, err := io.ReadAll(body)
			_ = body.Close()
			want := "ab"
			if format == "wav_24000" {
				want = "a"
			}
			if err != nil || string(audio) != want || strings.Count(timing.String(), "\n") != len(want) || strings.Contains(timing.String(), "audio_base64") || !strings.Contains(timing.String(), "character_start_times_seconds") {
				t.Fatal(string(audio), timing.String(), err)
			}
			if got := Metrics(h); got != "request-id=req character-cost=2" {
				t.Fatal(got)
			}
		})
	}
}

func TestSpeechBody(t *testing.T) {
	c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		for key, want := range map[string]string{
			"previous_request_ids": `["a","b"]`, "next_text": `"next"`, "pronunciation_dictionary_locators": `[{"pronunciation_dictionary_id":"d","version_id":"v"},{"pronunciation_dictionary_id":"e"}]`,
			"voice_settings": `{"clone_strength":0}`, "use_pvc_as_ivc": "false", "audio_effects": `{"filter_preset_id":"radio","environment_id":"hall","background_noise_id":"cafe","distance":0.1,"send_level":0,"pan":-0.2}`,
		} {
			if string(body[key]) != want {
				t.Errorf("%s: %s", key, body[key])
			}
		}
		_, _ = io.WriteString(w, "audio")
	})
	zero, pvc := 0.0, false
	_, err := c.ConvertTTS(t.Context(), "id", TTSRequest{Text: "Hello", ModelID: "eleven_v4", PreviousIDs: []string{"a", "b"}, NextText: "next", Dictionaries: []Locator{{"d", "v"}, {"e", ""}}, VoiceSettings: &VoiceSettings{CloneStrength: &zero}, UsePVCAsIVC: &pvc, Effects: &AudioEffects{"radio", "hall", "cafe", 0.1, &zero, -0.2}})
	if err != nil {
		t.Fatal(err)
	}
}

func TestFailedAudio(t *testing.T) {
	for _, payload := range []string{"", `{"detail":{"message":"denied"}}`, `{"audio_base64":"!"}`, `{"audio_base64":"YQ=="}{`} {
		c := fixture(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, payload) })
		if _, err := c.ConvertTTS(t.Context(), "v", TTSRequest{Timing: io.Discard}); err == nil {
			t.Errorf("accepted %s", payload)
		}
	}
	c := fixture(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"detail":"denied"}`)
	})
	if _, err := c.ConvertTTS(t.Context(), "v", TTSRequest{}); err == nil || !strings.Contains(err.Error(), "denied") {
		t.Fatal(err)
	}
}

func TestErrorsAndRetries(t *testing.T) {
	for _, tc := range []struct {
		code          int
		payload, want string
		attempts      int
	}{
		{401, `{"detail":{"type":"auth","code":"bad_key","message":"test-secret","request_id":"abc"}}`, "request-id=abc", 1},
		{422, `{"detail":[{"loc":["body","seed"],"msg":"out of range","type":"invalid"}]}`, "[body seed] invalid out of range", 1},
		{429, `{"detail":{"status":"quota_exceeded"}}`, "quota_exceeded", 1},
		{429, `{"detail":{"code":"concurrent_limit_exceeded"}}`, "concurrent_limit_exceeded", 3},
		{503, "unavailable", "503", 1},
		{302, "", "302", 1},
	} {
		calls := 0
		c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
			calls++
			data, _ := io.ReadAll(r.Body)
			if !bytes.Contains(data, []byte("hello")) {
				t.Error("missing replay body")
			}
			w.Header().Set("Location", "/elsewhere")
			w.Header().Set("Current-Concurrent-Requests", "4")
			w.Header().Set("Maximum-Concurrent-Requests", "4")
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(tc.code)
			_, _ = io.WriteString(w, tc.payload)
		})
		_, err := c.ConvertTTS(t.Context(), "v", TTSRequest{Text: "hello"})
		if err == nil || calls != tc.attempts || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "maximum-concurrent-requests=4") || strings.Contains(err.Error(), "test-secret") {
			t.Errorf("%d: calls=%d err=%v", tc.code, calls, err)
		}
	}
}

func TestCatalogRetryAndContext(t *testing.T) {
	attempts := 0
	c := fixture(t, func(w http.ResponseWriter, _ *http.Request) {
		attempts++
		if attempts == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(503)
			return
		}
		if attempts == 2 {
			_, _ = io.WriteString(w, `{"voices":[]}`)
			return
		}
		w.Header().Set("Retry-After", "2")
		w.WriteHeader(429)
	})
	if _, err := c.ListVoices(t.Context()); err != nil || attempts != 2 {
		t.Fatal(attempts, err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err := c.ListVoices(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	if retryDelay("", 1) <= retryDelay("", 0) || retryDelay("15", 0) != 15*time.Second || retryDelay(time.Now().Add(time.Minute).UTC().Format(http.TimeFormat), 0) < 55*time.Second {
		t.Fatal("retry delay")
	}
}

func TestInvalidEndpoints(t *testing.T) {
	c := fixture(t, func(http.ResponseWriter, *http.Request) { t.Error("unexpected request") })
	for _, id := range []string{"", "..", "a/b", "%2f"} {
		if _, err := c.GetVoice(t.Context(), id); err == nil {
			t.Fatal(id)
		}
		if _, err := c.ConvertTTS(t.Context(), id, TTSRequest{}); err == nil {
			t.Fatal(id)
		}
	}
	if _, err := NewClient("test", "file:///tmp").Models(t.Context()); err == nil {
		t.Fatal("accepted non-HTTP URL")
	}
}
