package elevenlabs

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

// TestLive spends credits only when explicitly enabled. No account writes.
func TestLive(t *testing.T) {
	key := os.Getenv("ELEVENLABS_API_KEY")
	if os.Getenv("SAG_LIVE") != "1" || key == "" {
		t.Skip("requires SAG_LIVE=1 and ELEVENLABS_API_KEY")
	}
	voice := os.Getenv("ELEVENLABS_VOICE_ID")
	ctx, cancel := context.WithTimeout(t.Context(), 150*time.Second)
	defer cancel()
	c := NewClient(key, "")
	models, err := c.Models(ctx)
	if err != nil || len(models) == 0 {
		t.Fatalf("models: %v", err)
	}
	voices, err := c.ListVoices(ctx)
	if err != nil || len(voices) == 0 {
		t.Fatalf("voices: %v", err)
	}
	var selected Voice
	for _, v := range voices {
		if (voice != "" && v.VoiceID == voice) || (voice == "" && v.Category == "premade") {
			selected = v
			break
		}
	}
	if selected.VoiceID == "" {
		t.Fatal("set ELEVENLABS_VOICE_ID to a workspace voice from sag voices")
	}
	voice = selected.VoiceID
	details, err := c.GetVoice(ctx, voice)
	if err != nil || details.VoiceID != voice {
		t.Fatalf("workspace voice: %v", err)
	}
	matched, err := c.SearchVoices(ctx, details.Name, 2)
	if err != nil || len(matched) == 0 {
		t.Fatalf("search: %v", err)
	}
	shared, _, err := c.Library(ctx, "", 0, 1)
	if err != nil || len(shared) == 0 {
		t.Fatalf("library: %v", err)
	}
	if _, err = c.Subscription(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err = c.Effects(ctx); err != nil {
		t.Fatal(err)
	}
	dicts, err := c.Dictionaries(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Log("catalogs, voice search, details and quota OK")
	var locators []Locator
	if len(dicts) > 0 {
		locators = []Locator{{ID: dicts[0].ID, Version: dicts[0].Version}}
	}
	var previous string
	half, style, speed, boost, seed := 0.5, 0.1, 1.05, true, uint32(0)
	for _, tc := range []struct {
		model, format string
		stream, timed bool
	}{
		{"eleven_multilingual_v2", "mp3_44100_128", true, false},
		{"eleven_multilingual_v2", "wav_24000", false, true},
		{"eleven_v4", "pcm_24000", true, true},
		{"eleven_v4_turbo", "opus_48000_64", false, false},
		{"eleven_v3", "mp3_44100_128", false, false},
		{"eleven_v3_conversational", "mp3_44100_128", true, false},
		{"eleven_flash_v2_5", "ulaw_8000", true, false},
		{"eleven_flash_v2", "alaw_8000", true, false},
	} {
		t.Run(tc.model+"/"+tc.format, func(t *testing.T) {
			var timing bytes.Buffer
			var h http.Header
			r := TTSRequest{Text: "Hello.", ModelID: tc.model, OutputFormat: tc.format, Headers: &h}
			if tc.timed {
				r.Timing = &timing
			}
			switch tc.model {
			case "eleven_multilingual_v2":
				r.VoiceSettings = &VoiceSettings{Stability: &half, SimilarityBoost: &half, Style: &style, Speed: &speed, UseSpeakerBoost: &boost}
				r.Dictionaries = locators
				if previous != "" {
					r.PreviousIDs = []string{previous}
				} else {
					r.PreviousText = "Hi."
					r.NextText = "Bye."
				}
			case "eleven_flash_v2_5":
				r.LanguageCode = "en"
				r.Seed = &seed
				r.ApplyTextNormalization = "auto"
			case "eleven_v4_turbo":
				r.Effects = &AudioEffects{Distance: 0.2}
			case "eleven_v3":
				r.VoiceSettings = &VoiceSettings{Stability: &half}
			case "eleven_v4":
				r.VoiceSettings = &VoiceSettings{Stability: &half, SimilarityBoost: &half}
			}
			var data []byte
			var err error
			if tc.stream {
				body, openErr := c.StreamTTS(ctx, voice, r)
				if openErr != nil {
					t.Fatal(openErr)
				}
				data, err = io.ReadAll(body)
				_ = body.Close()
			} else {
				data, err = c.ConvertTTS(ctx, voice, r)
			}
			if err != nil || len(data) < 32 {
				t.Fatalf("audio: %d bytes, %v", len(data), err)
			}
			if tc.timed {
				verifyTiming(t, &timing)
			}
			if strings.HasPrefix(tc.format, "wav_") && (!bytes.HasPrefix(data, []byte("RIFF")) || string(data[8:12]) != "WAVE") {
				t.Fatal("invalid WAV")
			}
			if tc.model == "eleven_multilingual_v2" && tc.stream {
				previous = h.Get("request-id")
				if previous == "" {
					t.Fatal("missing request-id for stitching")
				}
			}
			t.Logf("text=%d bytes=%d cost=%s", len(r.Text), len(data), h.Get("character-cost"))
		})
	}
	t.Run("websocket", func(t *testing.T) {
		var timing bytes.Buffer
		r := TTSRequest{ModelID: "eleven_flash_v2_5", OutputFormat: "mp3_44100_128", Timing: &timing, LanguageCode: "en", Seed: &seed, ApplyTextNormalization: "auto"}
		const input = "Hi.\nBye."
		body, err := c.StreamInput(ctx, voice, r, strings.NewReader(input), SocketOptions{Inactivity: 20})
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(body)
		_ = body.Close()
		if err != nil || len(data) < 32 {
			t.Fatalf("socket: %d bytes, %v", len(data), err)
		}
		verifyTiming(t, &timing)
		t.Logf("text=%d bytes=%d", len(input)+1, len(data))
	})
}

func verifyTiming(t *testing.T, buf *bytes.Buffer) {
	t.Helper()
	dec := json.NewDecoder(buf)
	var row struct{ Alignment json.RawMessage }
	if err := dec.Decode(&row); err != nil || len(row.Alignment) < 5 {
		t.Fatalf("missing alignment: %v", err)
	}
}
