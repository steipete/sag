package elevenlabs

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"

	"github.com/steipete/sag/internal/tts"
)

// Voice is the CLI's shared catalog entry.
type Voice = tts.Voice

// ListVoices walks the full workspace catalog for name resolution.
func (c *Client) ListVoices(ctx context.Context) ([]Voice, error) {
	return c.SearchVoices(ctx, "", 0)
}

// SearchVoices pages through v2 even for unfiltered listings.
func (c *Client) SearchVoices(ctx context.Context, search string, limit int) ([]Voice, error) {
	size := 100
	if limit > 0 {
		size = min(limit, size)
	}
	q := url.Values{"page_size": {strconv.Itoa(size)}, "include_total_count": {"false"}}
	if term := strings.TrimSpace(search); term != "" {
		q.Set("search", term)
	}
	var voices []Voice
	seen := map[string]bool{"": true}
	for {
		var page struct {
			Voices []Voice
			More   bool   `json:"has_more"`
			Next   string `json:"next_page_token"`
		}
		if err := c.get(ctx, "/v2/voices", q, &page); err != nil {
			return nil, err
		}
		if page.Voices == nil {
			return nil, errors.New("missing voices array")
		}
		voices = append(voices, page.Voices...)
		if limit > 0 && len(voices) >= limit {
			return voices[:limit], nil
		}
		if !page.More {
			return voices, nil
		}
		if seen[page.Next] {
			return nil, errors.New("missing or repeated voice page token")
		}
		seen[page.Next] = true
		q.Set("next_page_token", page.Next)
	}
}

// GetVoice retrieves one voice from the workspace.
func (c *Client) GetVoice(ctx context.Context, id string) (Voice, error) {
	if !validID(id) {
		return Voice{}, errors.New("invalid voice ID")
	}
	var voice Voice
	err := c.get(ctx, "/v1/voices/"+id, nil, &voice)
	if err == nil && voice.VoiceID == "" {
		return Voice{}, errors.New("missing voice ID")
	}
	return voice, err
}

// Library returns one explicit page. Deep library searches consume a growing rate budget.
func (c *Client) Library(ctx context.Context, search string, page, size int) ([]Voice, bool, error) {
	q := url.Values{"page": {strconv.Itoa(page)}, "page_size": {strconv.Itoa(size)}}
	if search != "" {
		q.Set("search", search)
	}
	var result struct {
		Voices []struct {
			Voice
			Language, Accent, Age, Gender, Descriptive string
			UseCase                                    string `json:"use_case"`
		}
		More bool `json:"has_more"`
	}
	if err := c.get(ctx, "/v1/shared-voices", q, &result); err != nil {
		return nil, false, err
	}
	voices := make([]Voice, 0, len(result.Voices))
	for _, entry := range result.Voices {
		v := entry.Voice
		v.Labels = map[string]string{"language": entry.Language, "accent": entry.Accent, "age": entry.Age, "gender": entry.Gender, "descriptive": entry.Descriptive, "use_case": entry.UseCase}
		voices = append(voices, v)
	}
	return voices, result.More, nil
}

// Model describes current TTS capabilities from the authenticated catalog.
type Model struct {
	ID        string `json:"model_id"`
	Name      string `json:"name"`
	Speech    bool   `json:"can_do_text_to_speech"`
	Style     *bool  `json:"can_use_style"`
	Boost     *bool  `json:"can_use_speaker_boost"`
	Limit     int    `json:"maximum_text_length_per_request"`
	Languages []struct {
		ID string `json:"language_id"`
	} `json:"languages"`
}

// Models returns only models advertised for speech synthesis.
func (c *Client) Models(ctx context.Context) ([]Model, error) {
	var models []Model
	if err := c.get(ctx, "/v1/models", nil, &models); err != nil {
		return nil, err
	}
	speech := models[:0]
	for _, m := range models {
		if m.Speech {
			speech = append(speech, m)
		}
	}
	return speech, nil
}

// Quota excludes invoices and other account details.
type Quota struct {
	Tier   string `json:"tier"`
	Status string `json:"status"`
	Count  int64  `json:"character_count"`
	Limit  int64  `json:"character_limit"`
	Reset  *int64 `json:"next_character_count_reset_unix"`
}

// Subscription reads the current billing period usage.
func (c *Client) Subscription(ctx context.Context) (Quota, error) {
	var quota Quota
	err := c.get(ctx, "/v1/user/subscription", nil, &quota)
	return quota, err
}

// Dictionary identifies the latest version of a pronunciation dictionary.
type Dictionary struct {
	ID      string `json:"id"`
	Version string `json:"latest_version_id"`
	Name    string `json:"name"`
}

// Dictionaries enumerates active pronunciation dictionaries.
func (c *Client) Dictionaries(ctx context.Context) ([]Dictionary, error) {
	q := url.Values{"page_size": {"100"}, "include_archived": {"false"}}
	seen := map[string]bool{"": true}
	var result []Dictionary
	for {
		var page struct {
			Items []Dictionary `json:"pronunciation_dictionaries"`
			More  bool         `json:"has_more"`
			Next  string       `json:"next_cursor"`
		}
		if err := c.get(ctx, "/v1/pronunciation-dictionaries", q, &page); err != nil {
			return nil, err
		}
		result = append(result, page.Items...)
		if !page.More {
			return result, nil
		}
		if seen[page.Next] {
			return nil, errors.New("missing or repeated dictionary cursor")
		}
		seen[page.Next] = true
		q.Set("cursor", page.Next)
	}
}

// Effects returns the public filter, background and environment catalog as JSON.
func (c *Client) Effects(ctx context.Context) (json.RawMessage, error) {
	var catalog json.RawMessage
	err := c.get(ctx, "/v1/audio-effects/catalog", nil, &catalog)
	return catalog, err
}
