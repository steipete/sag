package cmd

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/steipete/sag/internal/elevenlabs"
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
