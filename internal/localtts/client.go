// Package localtts adapts a separately managed, loopback-only speech runtime.
package localtts

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/steipete/sag/internal/tts"
)

// DefaultBaseURL is the separately managed local runtime endpoint.
const DefaultBaseURL = "http://127.0.0.1:8880/v1"

// Client uses the Kokoro-FastAPI speech and voice-list protocol without owning a model process.
type Client struct {
	base *url.URL
	http *http.Client
}

// NewClient only permits literal loopback addresses. DNS, proxy environment
// variables and redirects cannot route private text to an external service.
func NewClient(raw string) (*Client, error) {
	if raw == "" {
		raw = DefaultBaseURL
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, errors.New("invalid local runtime URL")
	}
	ip, err := netip.ParseAddr(u.Hostname())
	if err != nil || !ip.IsLoopback() || ip.Zone() != "" ||
		(u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.Opaque != "" {
		return nil, errors.New("local runtime URL must use HTTP(S) and a literal loopback IP, without credentials, query or fragment")
	}
	transport := &http.Transport{
		Proxy:               nil,
		DialContext:         (&net.Dialer{Timeout: 10 * time.Second}).DialContext,
		TLSHandshakeTimeout: 10 * time.Second,
	}
	return &Client{base: u, http: &http.Client{
		Transport: transport,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return errors.New("local runtime redirects are not allowed")
		},
	}}, nil
}

// Request is the local runtime's OpenAI-compatible speech payload.
type Request struct {
	Model          string  `json:"model"`
	Input          string  `json:"input"`
	Voice          string  `json:"voice"`
	Speed          float64 `json:"speed"`
	ResponseFormat string  `json:"response_format"`
}

func (c *Client) request(ctx context.Context, method, endpoint string, body io.Reader) (*http.Response, error) {
	u := c.base.JoinPath(endpoint)
	req, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		var op *net.OpError
		if errors.As(err, &op) && op.Op == "dial" {
			return nil, fmt.Errorf("cannot connect to local runtime, start Kokoro-FastAPI or check --base-url: %w", err)
		}
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_ = resp.Body.Close()
		// Runtime error bodies can echo private input text.
		switch resp.StatusCode {
		case http.StatusBadRequest, http.StatusUnprocessableEntity:
			if endpoint == "audio/speech" {
				return nil, fmt.Errorf("local runtime returned HTTP %d: check input, --model-id and voice (run 'sag voices --provider local')", resp.StatusCode)
			}
		case http.StatusNotFound:
			return nil, errors.New("local runtime returned HTTP 404: check --base-url (include /v1 for Kokoro-FastAPI)")
		}
		return nil, fmt.Errorf("local runtime returned HTTP %d", resp.StatusCode)
	}
	return resp, nil
}

// StreamTTS opens a streaming MP3 response.
func (c *Client) StreamTTS(ctx context.Context, payload Request) (io.ReadCloser, error) {
	return c.speech(ctx, payload, true)
}

func (c *Client) speech(ctx context.Context, payload Request, stream bool) (io.ReadCloser, error) {
	body, err := json.Marshal(struct {
		Request
		Stream bool `json:"stream"`
	}{payload, stream})
	if err != nil {
		return nil, err
	}
	resp, err := c.request(ctx, http.MethodPost, "audio/speech", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	contentType, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	switch contentType {
	case "audio/mpeg", "audio/mp3", "application/octet-stream":
		return &audioStream{ReadCloser: resp.Body}, nil
	default:
		_ = resp.Body.Close()
		return nil, errors.New("local runtime did not return MP3 audio")
	}
}

type audioStream struct {
	io.ReadCloser
	started bool
}

func (s *audioStream) Read(p []byte) (int, error) {
	n, err := s.ReadCloser.Read(p)
	s.started = s.started || n > 0
	if err == io.EOF && !s.started {
		return 0, errors.New("local runtime returned empty audio")
	}
	if err != nil && err != io.EOF {
		return n, fmt.Errorf("local audio interrupted: %w", err)
	}
	return n, err
}

// ConvertTTS reads a bounded complete MP3 response.
func (c *Client) ConvertTTS(ctx context.Context, payload Request) ([]byte, error) {
	body, err := c.speech(ctx, payload, false)
	if err != nil {
		return nil, err
	}
	defer func() { _ = body.Close() }()
	const maxAudio = 64 << 20
	data, err := io.ReadAll(io.LimitReader(body, maxAudio+1))
	if len(data) > maxAudio {
		return nil, errors.New("local runtime audio exceeds 64 MiB; use streaming")
	}
	return data, err
}

// ListVoices lists local voice IDs without remote preview URLs.
func (c *Client) ListVoices(ctx context.Context) ([]tts.Voice, error) {
	resp, err := c.request(ctx, http.MethodGet, "audio/voices", nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	var result struct {
		Voices       []json.RawMessage `json:"voices"`
		DefaultVoice string            `json:"default_voice"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result); err != nil {
		return nil, errors.New("invalid local runtime voice list")
	}
	voices := make([]tts.Voice, 0, len(result.Voices))
	for _, raw := range result.Voices {
		var voice struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		}
		if err := json.Unmarshal(raw, &voice); err != nil {
			// Kokoro-FastAPI before 0.3 exposes the documented legacy string list.
			if err := json.Unmarshal(raw, &voice.ID); err != nil {
				return nil, errors.New("invalid local runtime voice entry")
			}
		}
		if strings.TrimSpace(voice.ID) == "" {
			return nil, errors.New("local runtime voice entry has no ID")
		}
		if voice.Name == "" {
			voice.Name = voice.ID
		}
		voices = append(voices, tts.Voice{VoiceID: voice.ID, Name: voice.Name, Category: "local", IsDefault: voice.ID == result.DefaultVoice})
	}
	return voices, nil
}

// SearchVoices filters the local voice catalog.
func (c *Client) SearchVoices(ctx context.Context, query string, limit int) ([]tts.Voice, error) {
	voices, err := c.ListVoices(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]tts.Voice, 0)
	for _, voice := range voices {
		if strings.Contains(strings.ToLower(voice.Name), strings.ToLower(query)) {
			result = append(result, voice)
			if limit > 0 && len(result) == limit {
				break
			}
		}
	}
	return result, nil
}

// GetVoice resolves one local voice ID.
func (c *Client) GetVoice(ctx context.Context, id string) (tts.Voice, error) {
	voices, err := c.ListVoices(ctx)
	if err != nil {
		return tts.Voice{}, err
	}
	for _, voice := range voices {
		if voice.VoiceID == id {
			return voice, nil
		}
	}
	return tts.Voice{}, errors.New("local voice not found")
}
