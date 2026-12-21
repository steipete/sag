package elevenlabs

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

// SocketOptions controls incremental TTS input.
type SocketOptions struct {
	Characters *int
	Auto       bool
	SSML       bool
	Inactivity int
	Schedule   []int
	Flush      bool
}

// StreamInput sends text as lines arrive and consumes audio concurrently.
func (c *Client) StreamInput(parent context.Context, id string, r TTSRequest, input io.Reader, opts SocketOptions) (io.ReadCloser, error) {
	if !validID(id) {
		return nil, errors.New("invalid voice ID")
	}
	q := r.query()
	q.Set("model_id", r.ModelID)
	if r.LanguageCode != "" {
		q.Set("language_code", r.LanguageCode)
	}
	if r.Seed != nil {
		q.Set("seed", strconv.FormatUint(uint64(*r.Seed), 10))
	}
	if r.ApplyTextNormalization != "" {
		q.Set("apply_text_normalization", r.ApplyTextNormalization)
	}
	if opts.Auto {
		q.Set("auto_mode", "true")
	}
	if opts.SSML {
		q.Set("enable_ssml_parsing", "true")
	}
	if opts.Inactivity != 0 {
		q.Set("inactivity_timeout", strconv.Itoa(opts.Inactivity))
	}
	if r.Timing != nil {
		q.Set("sync_alignment", "true")
	}
	u, err := c.endpoint("/v1/text-to-speech/"+id+"/stream-input", q)
	if err != nil {
		return nil, err
	}
	conn, resp, err := websocket.Dial(parent, u.String(), &websocket.DialOptions{
		HTTPClient: c.httpClient, HTTPHeader: http.Header{"Xi-Api-Key": {c.apiKey}},
	})
	if err != nil {
		if resp != nil && resp.Body != nil {
			return nil, c.responseError(resp)
		}
		return nil, err
	}
	if r.Headers != nil {
		*r.Headers = resp.Header
	}
	conn.SetReadLimit(16 << 20)
	init := map[string]any{"text": " "}
	if r.VoiceSettings != nil {
		init["voice_settings"] = r.VoiceSettings
	}
	if len(r.Dictionaries) > 0 {
		init["pronunciation_dictionary_locators"] = r.Dictionaries
	}
	if len(opts.Schedule) > 0 {
		init["generation_config"] = map[string][]int{"chunk_length_schedule": opts.Schedule}
	}
	if err := wsjson.Write(parent, conn, init); err != nil {
		_ = conn.CloseNow()
		return nil, err
	}
	ctx, cancel := context.WithCancelCause(parent)
	s := &socketReader{ctx: ctx, cancel: cancel, conn: conn, client: c, finished: make(chan int, 1), characters: opts.Characters}
	if r.Timing != nil {
		s.timing = json.NewEncoder(r.Timing)
	}
	go func() {
		if err := sendLines(ctx, conn, input, opts.Flush, s.finished); err != nil {
			cancel(err)
		}
	}()
	return &audioBody{Reader: s, Closer: s}, nil
}

func sendLines(ctx context.Context, conn *websocket.Conn, input io.Reader, flush bool, finished chan<- int) error {
	scan := bufio.NewScanner(input)
	scan.Buffer(nil, 1<<20)
	sent := 0
	for scan.Scan() {
		if err := ctx.Err(); err != nil {
			return err
		}
		line := scan.Text()
		if strings.TrimSpace(line) == "" {
			continue
		}
		if err := wsjson.Write(ctx, conn, map[string]any{"text": line + " ", "flush": flush}); err != nil {
			return err
		}
		sent += utf8.RuneCountInString(line) + 1
	}
	if err := scan.Err(); err != nil {
		return fmt.Errorf("read streaming input: %w", err)
	}
	if sent == 0 {
		return errors.New("empty WebSocket input")
	}
	finished <- sent
	return wsjson.Write(ctx, conn, map[string]string{"text": ""})
}

type socketReader struct {
	finished   chan int
	characters *int
	ctx        context.Context
	cancel     context.CancelCauseFunc
	conn       *websocket.Conn
	client     *Client
	timing     *json.Encoder
	audio      bytes.Reader
	final      bool
}

func (s *socketReader) Close() error {
	s.cancel(context.Canceled)
	return s.conn.CloseNow()
}

func (s *socketReader) Read(p []byte) (int, error) {
	for s.audio.Len() == 0 {
		if s.final {
			return 0, io.EOF
		}
		var frame struct {
			Audio []byte `json:"audio"`
			Final bool   `json:"isFinal"`
			// The handshake example uses snake case, the schema uses camel case.
			FinalSnake bool            `json:"is_final"`
			Error      string          `json:"error"`
			Message    string          `json:"message"`
			Alignment  json.RawMessage `json:"alignment"`
			Normalized json.RawMessage `json:"normalizedAlignment"`
		}
		if err := wsjson.Read(s.ctx, s.conn, &frame); err != nil {
			if cause := context.Cause(s.ctx); cause != nil {
				return 0, cause
			}
			return 0, fmt.Errorf("WebSocket ended before isFinal: %s", s.client.redact(err.Error()))
		}
		if frame.Error != "" || frame.Message != "" {
			return 0, errors.New(s.client.redact("ElevenLabs WebSocket: " + frame.Error + " " + frame.Message))
		}
		if frame.Final || frame.FinalSnake {
			select {
			case n := <-s.finished:
				if s.characters != nil {
					*s.characters = n
				}
			default:
				return 0, errors.New("WebSocket finalized before input ended")
			}
			s.final = true
		}
		if len(frame.Audio) == 0 {
			continue
		}
		if s.timing != nil {
			if err := s.timing.Encode(map[string]json.RawMessage{"alignment": frame.Alignment, "normalizedAlignment": frame.Normalized}); err != nil {
				return 0, err
			}
		}
		s.audio.Reset(frame.Audio)
	}
	return s.audio.Read(p)
}
