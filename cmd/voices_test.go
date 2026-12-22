package cmd

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/steipete/sag/internal/elevenlabs"
	"github.com/steipete/sag/internal/tts"
)

func TestVoicesCommand(t *testing.T) {
	resetRootCommandState()
	resetProviderEnv(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/voices" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"voices":[{"voice_id":"id1","name":"Alpha","category":"premade"}]}`))
	}))
	defer srv.Close()

	cfg.APIKey = "key"
	cfg.BaseURL = srv.URL

	restore, readOut := captureStdout(t)
	defer restore()

	buf := &bytes.Buffer{}
	rootCmd.SetOut(buf)
	rootCmd.SetErr(buf)
	rootCmd.SetArgs([]string{"voices", "--limit", "1"})

	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("rootCmd execute: %v", err)
	}

	out := buf.String() + readOut()
	if !bytes.Contains([]byte(out), []byte("VOICE ID")) {
		t.Fatalf("expected table output, got %q", out)
	}

	// reset args to avoid polluting other tests
	rootCmd.SetArgs(nil)
}

func TestFilterVoicesByName(t *testing.T) {
	voices := []elevenlabs.Voice{
		{VoiceID: "id1", Name: "Sarah"},
		{VoiceID: "id2", Name: "Roger - Casual"},
		{VoiceID: "id3", Name: "ROGUE"},
	}

	filtered := filterVoicesByName(voices, "rog")
	if len(filtered) != 2 {
		t.Fatalf("expected 2 voices, got %d", len(filtered))
	}
	if filtered[0].VoiceID != "id2" || filtered[1].VoiceID != "id3" {
		t.Fatalf("unexpected filter order: %+v", filtered)
	}
}

func TestVoicesCommandTryRequiresFilter(t *testing.T) {
	resetRootCommandState()
	resetProviderEnv(t)

	cfg.APIKey = "key"
	cfg.BaseURL = "http://example.invalid"
	buf := &bytes.Buffer{}
	rootCmd.SetOut(buf)
	rootCmd.SetErr(buf)
	rootCmd.SetArgs([]string{"voices", "--try"})

	err := rootCmd.Execute()
	if err == nil || !strings.Contains(err.Error(), "--try requires") {
		t.Fatalf("expected --try requires error, got %v", err)
	}

	rootCmd.SetArgs(nil)
}

func TestParseLabelFilters(t *testing.T) {
	filters, err := parseLabelFilters([]string{"Accent=British", "use_case=Character"})
	if err != nil {
		t.Fatalf("parseLabelFilters error: %v", err)
	}
	if len(filters) != 2 {
		t.Fatalf("expected 2 filters, got %d", len(filters))
	}
	if filters[0].key != "accent" || filters[0].value != "british" {
		t.Fatalf("unexpected filter: %+v", filters[0])
	}
}

func TestFilterVoicesByLabels(t *testing.T) {
	voices := []elevenlabs.Voice{
		{VoiceID: "id1", Name: "Alpha", Labels: map[string]string{"accent": "British", "gender": "male"}},
		{VoiceID: "id2", Name: "Beta", Labels: map[string]string{"accent": "American"}},
		{VoiceID: "id3", Name: "Gamma", Labels: map[string]string{"Accent": "British"}},
	}
	filters, err := parseLabelFilters([]string{"accent=british"})
	if err != nil {
		t.Fatalf("parseLabelFilters error: %v", err)
	}
	filtered := filterVoicesByLabels(voices, filters)
	if len(filtered) != 2 {
		t.Fatalf("expected 2 voices, got %d", len(filtered))
	}
	if filtered[0].VoiceID != "id1" || filtered[1].VoiceID != "id3" {
		t.Fatalf("unexpected filtered order: %+v", filtered)
	}
}

func TestRankVoicesByQuery(t *testing.T) {
	voices := []elevenlabs.Voice{
		{VoiceID: "id1", Name: "Calm Narrator", Description: "Relaxed, smooth storyteller"},
		{VoiceID: "id2", Name: "Mad Lab", Description: "Crazy scientist with wild energy", Labels: map[string]string{"use_case": "character"}},
		{VoiceID: "id3", Name: "Plain Voice", Description: "Neutral"},
	}
	ranked := rankVoicesByQuery(voices, "crazy scientist")
	if len(ranked) == 0 {
		t.Fatalf("expected ranked voices, got none")
	}
	if ranked[0].VoiceID != "id2" {
		t.Fatalf("expected id2 first, got %s", ranked[0].VoiceID)
	}
}

func serveSixtyDBVoices(t *testing.T) (string, *atomic.Int32) {
	t.Helper()
	resetRootCommandState()
	resetProviderEnv(t)
	t.Cleanup(resetRootCommandState)
	t.Setenv("SIXTYDB_API_KEY", "fixture")
	home := t.TempDir()
	for _, key := range []string{"HOME", "XDG_CACHE_HOME", "LocalAppData"} {
		t.Setenv(key, home)
	}

	var lookups atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/default-voices":
			_, _ = io.WriteString(w, `{"success":true,"data":[{"voice_id":"a","name":"River One"},{"voice_id":"b","name":"River Two"}]}`)
		case "/myvoices":
			_, _ = io.WriteString(w, `{"success":true,"data":[]}`)
		case "/voices/a":
			lookups.Add(1)
			_, _ = io.WriteString(w, `{"id":"a","accent":"American"}`)
		case "/voices/b":
			lookups.Add(1)
			_, _ = io.WriteString(w, `{"id":"b","accent":"Irish","description":"soothing"}`)
		default:
			t.Error(r.URL)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL, &lookups
}

func TestSixtyDBSearchFiltersBeforeLimit(t *testing.T) {
	url, lookups := serveSixtyDBVoices(t)

	for _, filter := range [][]string{{"--label", "accent=irish"}, {"--query", "soothing"}} {
		t.Run(filter[0], func(t *testing.T) {
			resetRootCommandState()
			cfg.BaseURL = url
			rootCmd.SetErr(io.Discard)
			rootCmd.SetArgs(append([]string{"voices", "--search", "River", "--limit", "1"}, filter...))
			restore, read := captureStdout(t)
			defer restore()
			err := rootCmd.Execute()
			if got := read(); err != nil || !strings.Contains(got, "River Two") || strings.Contains(got, "River One") {
				t.Fatalf("expected the second voice, got %q, %v", got, err)
			}
		})
	}
	if got := lookups.Load(); got != 2 {
		t.Fatalf("expected two detail requests and then cache hits, got %d", got)
	}
}

func TestSixtyDBPreviewLooksUpMissingURLOnce(t *testing.T) {
	url, lookups := serveSixtyDBVoices(t)
	for attempt := 1; attempt <= 2; attempt++ {
		resetRootCommandState()
		cfg.BaseURL = url
		rootCmd.SetArgs([]string{"voices", "--try", "--limit", "1"})
		if err := rootCmd.Execute(); err == nil || !strings.Contains(err.Error(), "no previews played") {
			t.Fatalf("expected unavailable preview, got %v", err)
		}
		if got := lookups.Load(); got != int32(attempt) {
			t.Fatalf("expected one lookup per invocation, got %d after %d", got, attempt)
		}
	}
}

func TestSixtyDBPreviewRefreshesOnlySelectedCachedRows(t *testing.T) {
	url, lookups := serveSixtyDBVoices(t)
	cache := newVoiceCache()
	for _, id := range []string{"a", "b"} {
		cache.Voices[id] = cachedVoice{
			Voice:     tts.Voice{Description: "cached storyteller"},
			UpdatedAt: time.Now(),
		}
	}
	path, err := voiceCachePath()
	if err != nil {
		t.Fatal(err)
	}
	if err := saveVoiceCache(path, cache); err != nil {
		t.Fatal(err)
	}
	cfg.BaseURL = url
	rootCmd.SetArgs([]string{"voices", "--query", "storyteller", "--try", "--limit", "1"})
	restore, read := captureStdout(t)
	defer restore()
	err = rootCmd.Execute()
	if got := read(); err == nil || !strings.Contains(err.Error(), "no previews played") || !strings.Contains(got, "River One") {
		t.Fatalf("expected cached match with no preview, got %q, %v", got, err)
	}
	if got := lookups.Load(); got != 1 {
		t.Fatalf("expected one selected voice lookup, got %d", got)
	}
}
