package elevenlabs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// TTSRequest separates body parameters from transport options.
type TTSRequest struct {
	Text                   string         `json:"text"`
	ModelID                string         `json:"model_id,omitempty"`
	VoiceSettings          *VoiceSettings `json:"voice_settings,omitempty"`
	Seed                   *uint32        `json:"seed,omitempty"`
	ApplyTextNormalization string         `json:"apply_text_normalization,omitempty"`
	LanguageCode           string         `json:"language_code,omitempty"`
	PreviousText           string         `json:"previous_text,omitempty"`
	NextText               string         `json:"next_text,omitempty"`
	PreviousIDs            []string       `json:"previous_request_ids,omitempty"`
	NextIDs                []string       `json:"next_request_ids,omitempty"`
	Dictionaries           []Locator      `json:"pronunciation_dictionary_locators,omitempty"`
	UsePVCAsIVC            *bool          `json:"use_pvc_as_ivc,omitempty"`
	Effects                *AudioEffects  `json:"audio_effects,omitempty"`
	OutputFormat           string         `json:"-"`
	NoLogging              bool           `json:"-"`
	Timing                 io.Writer      `json:"-"`
	Headers                *http.Header   `json:"-"`
}

// Locator pins a pronunciation dictionary, optionally to a version.
type Locator struct {
	ID      string `json:"pronunciation_dictionary_id"`
	Version string `json:"version_id,omitempty"`
}

// AudioEffects configures processing of synthesized speech.
type AudioEffects struct {
	Filter      string   `json:"filter_preset_id,omitempty"`
	Environment string   `json:"environment_id,omitempty"`
	Background  string   `json:"background_noise_id,omitempty"`
	Distance    float64  `json:"distance,omitempty"`
	Send        *float64 `json:"send_level,omitempty"`
	Pan         float64  `json:"pan,omitempty"`
}

// VoiceSettings overrides stored settings for one synthesis.
type VoiceSettings struct {
	Stability       *float64 `json:"stability,omitempty"`
	SimilarityBoost *float64 `json:"similarity_boost,omitempty"`
	Style           *float64 `json:"style,omitempty"`
	UseSpeakerBoost *bool    `json:"use_speaker_boost,omitempty"`
	Speed           *float64 `json:"speed,omitempty"`
	CloneStrength   *float64 `json:"clone_strength,omitempty"`
}

// RequiresConversion reports formats absent from both HTTP streaming endpoints.
func RequiresConversion(format string) bool {
	return strings.HasPrefix(format, "wav_")
}

func (r TTSRequest) query() url.Values {
	q := url.Values{}
	if r.OutputFormat != "" {
		q.Set("output_format", r.OutputFormat)
	}
	if r.NoLogging {
		q.Set("enable_logging", "false")
	}
	return q
}

// StreamTTS returns an incremental reader over one synthesis.
func (c *Client) StreamTTS(ctx context.Context, id string, r TTSRequest) (io.ReadCloser, error) {
	return c.OpenTTS(ctx, id, r, true)
}

// ConvertTTS reads a complete audio response before playback.
func (c *Client) ConvertTTS(ctx context.Context, id string, r TTSRequest) ([]byte, error) {
	body, err := c.OpenTTS(ctx, id, r, false)
	if err != nil {
		return nil, err
	}
	defer func() { _ = body.Close() }()
	return io.ReadAll(body)
}

// OpenTTS reads the response incrementally from either HTTP generation endpoint.
func (c *Client) OpenTTS(ctx context.Context, id string, r TTSRequest, stream bool) (io.ReadCloser, error) {
	if !validID(id) {
		return nil, errors.New("invalid voice ID")
	}
	route := "/v1/text-to-speech/" + id
	stream = stream && !RequiresConversion(r.OutputFormat)
	if stream {
		route += "/stream"
	}
	if r.Timing != nil {
		route += "/with-timestamps"
	}
	body, err := json.Marshal(r)
	if err != nil {
		return nil, err
	}
	resp, err := c.request(ctx, route, r.query(), body)
	if err != nil {
		return nil, err
	}
	if r.Headers != nil {
		*r.Headers = resp.Header
	}
	var reader io.Reader = resp.Body
	if r.Timing != nil && !stream {
		reader, err = readTimedConversion(resp.Body, r.Timing)
		if err != nil {
			_ = resp.Body.Close()
			return nil, err
		}
	} else if r.Timing != nil {
		reader = &timedReader{dec: json.NewDecoder(resp.Body), out: json.NewEncoder(r.Timing)}
	} else if strings.Contains(resp.Header.Get("Content-Type"), "json") {
		return nil, c.responseError(resp)
	}
	return &audioBody{Reader: reader, Closer: resp.Body}, nil
}

type audioBody struct {
	io.Reader
	io.Closer
	received bool
}

func (b *audioBody) Read(p []byte) (int, error) {
	n, err := b.Reader.Read(p)
	b.received = b.received || n > 0
	if err == io.EOF && !b.received {
		return 0, errors.New("ElevenLabs returned empty audio")
	}
	return n, err
}

// Keep provider timing units and chunk boundaries. Never duplicate audio in the sidecar.
type timedReader struct {
	dec   *json.Decoder
	out   *json.Encoder
	audio bytes.Reader
}

func (t *timedReader) Read(p []byte) (int, error) {
	if t.audio.Len() == 0 {
		var chunk struct {
			Audio      []byte          `json:"audio_base64"`
			Alignment  json.RawMessage `json:"alignment"`
			Normalized json.RawMessage `json:"normalized_alignment"`
		}
		if err := t.dec.Decode(&chunk); err != nil {
			return 0, err
		}
		if len(chunk.Audio) == 0 {
			return 0, errors.New("missing audio in timestamp response")
		}
		if err := t.out.Encode(map[string]json.RawMessage{"alignment": chunk.Alignment, "normalized_alignment": chunk.Normalized}); err != nil {
			return 0, fmt.Errorf("write timestamps: %w", err)
		}
		t.audio.Reset(chunk.Audio)
	}
	return t.audio.Read(p)
}
