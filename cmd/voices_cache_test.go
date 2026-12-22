package cmd

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/steipete/sag/internal/tts"
)

func TestMergeVoicePreservesAndOverlaysLabels(t *testing.T) {
	base := tts.Voice{
		VoiceID: "v1",
		Labels: map[string]string{
			"source": "default",
			"model":  "60db Quality",
		},
	}
	details := tts.Voice{
		VoiceID: "v1",
		Labels: map[string]string{
			"accent": "American",
			"model":  "override",
		},
		PreviewURL: "https://cdn.example.com/sample.mp3",
	}

	merged := mergeVoice(base, details)
	if merged.Labels["source"] != "default" {
		t.Fatalf("expected source label preserved, got %+v", merged.Labels)
	}
	if merged.Labels["model"] != "override" || merged.Labels["accent"] != "American" {
		t.Fatalf("expected detail labels merged, got %+v", merged.Labels)
	}
	if base.Labels["model"] != "60db Quality" || base.Labels["accent"] != "" {
		t.Fatalf("merge modified the catalog labels: %v", base.Labels)
	}
	if merged.PreviewURL != details.PreviewURL {
		t.Fatalf("expected preview URL copied, got %q", merged.PreviewURL)
	}
}

type voiceDetailsFixture struct {
	tts.VoiceCatalog
}

func (voiceDetailsFixture) GetVoice(_ context.Context, id string) (tts.Voice, error) {
	return tts.Voice{VoiceID: id, Description: "fresh"}, nil
}

func TestHydrateVoicesMixedCache(t *testing.T) {
	cache := newVoiceCache()
	voices := make([]tts.Voice, 12)
	for i := range voices {
		id := strconv.Itoa(i)
		voices[i].VoiceID = id
		if i%2 == 1 {
			cache.Voices[id] = cachedVoice{Voice: tts.Voice{Description: "cached"}, UpdatedAt: time.Now()}
		}
	}
	got, n := hydrateVoices(t.Context(), voiceDetailsFixture{}, voices, cache, nil)
	if n != len(voices) || len(cache.Voices) != n {
		t.Fatalf("metadata count %d, cache size %d, want %d", n, len(cache.Voices), len(voices))
	}
	for i, v := range got {
		want := "fresh"
		if i%2 == 1 {
			want = "cached"
		}
		if v.VoiceID != voices[i].VoiceID || v.Description != want || cache.Voices[v.VoiceID].Voice.Description != want {
			t.Fatalf("voice %d = %+v, want %s details", i, v, want)
		}
	}
}

func TestHydrateVoicesKeepsCacheHitsAfterDeadline(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 0)
	defer cancel()
	cache := newVoiceCache()
	cache.Voices["b"] = cachedVoice{
		Voice:     tts.Voice{PreviewURL: "https://example.invalid/preview"},
		UpdatedAt: time.Now(),
	}
	rows, count := hydrateVoices(ctx, voiceDetailsFixture{}, []tts.Voice{{VoiceID: "a"}, {VoiceID: "b"}}, cache, nil)
	if count != 1 || rows[1].PreviewURL == "" {
		t.Fatalf("expected the cached preview despite an expired lookup deadline, got %+v", rows)
	}
}
