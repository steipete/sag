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
	"strconv"
	"strings"
	"time"
)

// Client authenticates requests to one ElevenLabs origin.
type Client struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
}

// NewClient uses the caller's context for generation deadlines.
func NewClient(apiKey, baseURL string) *Client {
	if baseURL == "" {
		baseURL = "https://api.elevenlabs.io"
	}
	return &Client{baseURL: baseURL, apiKey: apiKey, httpClient: &http.Client{
		// A redirect could forward xi-api-key to another host.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (c *Client) endpoint(route string, query url.Values) (*url.URL, error) {
	u, err := url.Parse(c.baseURL)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.Fragment != "" {
		return nil, errors.New("invalid ElevenLabs base URL")
	}
	u = u.JoinPath(route)
	q := u.Query()
	for k, v := range query {
		q[k] = v
	}
	u.RawQuery = q.Encode()
	return u, nil
}

func validID(id string) bool {
	return strings.TrimSpace(id) != "" && id != "." && id != ".." && !strings.ContainsAny(id, "/\\%?#")
}

func (c *Client) get(ctx context.Context, route string, query url.Values, result any) error {
	resp, err := c.request(ctx, route, query, nil)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if err := json.NewDecoder(resp.Body).Decode(result); err != nil {
		return fmt.Errorf("decode %s: %w", route, err)
	}
	return nil
}

func (c *Client) request(ctx context.Context, route string, query url.Values, data []byte) (*http.Response, error) {
	u, err := c.endpoint(route, query)
	if err != nil {
		return nil, err
	}
	method := http.MethodGet
	if data != nil {
		method = http.MethodPost
	}
	for attempt := 0; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, method, u.String(), bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		req.Header.Set("xi-api-key", c.apiKey)
		req.Header.Set("Accept", "application/json")
		if data != nil {
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Accept", "*/*")
		}
		resp, err := c.httpClient.Do(req)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode == http.StatusOK {
			return resp, nil
		}
		failure := c.responseError(resp)
		// Only retry a billed request after an explicit pre-generation rejection.
		transient := resp.StatusCode == http.StatusTooManyRequests && failure.Code != "quota_exceeded"
		if method == http.MethodGet && (resp.StatusCode == 502 || resp.StatusCode == 503 || resp.StatusCode == 504) {
			transient = true
		}
		delay := retryDelay(resp.Header.Get("Retry-After"), attempt)
		if !transient || attempt >= 2 || delay > 10*time.Second {
			return nil, failure
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(delay):
		}
	}
}

func retryDelay(value string, attempt int) time.Duration {
	if sec, err := strconv.ParseUint(value, 10, 32); err == nil {
		return time.Duration(sec) * time.Second
	}
	if when, err := http.ParseTime(value); err == nil {
		return time.Until(when)
	}
	return (250 * time.Millisecond) << attempt
}

// Metrics selects non-secret generation and throttling headers for diagnostics.
func Metrics(h http.Header) string {
	var fields []string
	for _, key := range []string{"request-id", "x-trace-id", "character-cost", "current-concurrent-requests", "maximum-concurrent-requests", "retry-after", "x-ratelimit-limit", "x-ratelimit-remaining", "x-ratelimit-reset", "ratelimit-limit", "ratelimit-remaining", "ratelimit-reset"} {
		if value := h.Get(key); value != "" {
			fields = append(fields, key+"="+value)
		}
	}
	return strings.Join(fields, " ")
}

func (c *Client) redact(s string) string {
	if c.apiKey != "" {
		s = strings.ReplaceAll(s, c.apiKey, "[redacted]")
	}
	return strings.Join(strings.Fields(s), " ")
}

// APIError carries machine-readable status separately from its redacted message.
type APIError struct {
	Status  int
	Code    string
	message string
}

func (e *APIError) Error() string { return e.message }

func (c *Client) responseError(resp *http.Response) *APIError {
	defer func() { _ = resp.Body.Close() }()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<10))
	var body struct{ Detail json.RawMessage }
	var d struct {
		Type, Code, Status, Message, Param string
		RequestID                          string `json:"request_id"`
	}
	var validation []struct {
		Loc       []any
		Msg, Type string
	}
	message := ""
	if json.Unmarshal(data, &body) == nil {
		switch {
		case json.Unmarshal(body.Detail, &d) == nil:
			if d.Code == "" {
				d.Code = d.Status
			}
			message = strings.Join([]string{d.Type, d.Code, d.Param, d.Message}, " ")
			if d.RequestID != "" && resp.Header.Get("request-id") == "" {
				message += " request-id=" + d.RequestID
			}
		case json.Unmarshal(body.Detail, &validation) == nil:
			for _, v := range validation {
				message += fmt.Sprintf(" %v %s %s", v.Loc, v.Type, v.Msg)
			}
		default:
			_ = json.Unmarshal(body.Detail, &message)
		}
	}
	return &APIError{Status: resp.StatusCode, Code: c.redact(d.Code), message: c.redact(fmt.Sprintf("ElevenLabs %s %s %s", resp.Status, message, Metrics(resp.Header)))}
}
