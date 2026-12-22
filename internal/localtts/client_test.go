package localtts

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestEndpointBoundary(t *testing.T) {
	for _, endpoint := range []string{
		"https://example.com/v1", "http://localhost:8880/v1", "http://127.0.0.1.example/v1",
		"http://0.0.0.0:8880/v1", "file:///tmp/voice", "http://[fe80::1%25en0]/v1",
		"http://user:fixture@127.0.0.1/v1", "http://127.0.0.1/v1?key=fixture", "http://127.0.0.1/v1#fragment",
	} {
		if _, err := NewClient(endpoint); err == nil {
			t.Errorf("accepted %q", endpoint)
		}
	}
	for _, endpoint := range []string{"", "http://127.0.0.1:8880/v1", "http://[::1]:8880/v1", "https://127.0.0.2:8880/v1"} {
		if _, err := NewClient(endpoint); err != nil {
			t.Errorf("rejected %q: %v", endpoint, err)
		}
	}
}

func TestSpeechAndVoicesStayOnLoopback(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Header.Get("Authorization") != "" {
			t.Error("sent a credential")
		}
		switch r.URL.Path {
		case "/v1/audio/voices":
			_, _ = io.WriteString(w, `{"voices":[{"id":"af_heart","name":"af_heart"},{"id":"am_michael","name":"am_michael"}]}`)
		case "/v1/audio/speech":
			var payload Request
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Error(err)
			}
			if payload.Input != "synthetic local text" || payload.Model != "kokoro" || payload.Voice != "af_heart" || payload.ResponseFormat != "mp3" {
				t.Errorf("wrong payload: %+v", payload)
			}
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = io.WriteString(w, "synthetic-audio")
		default:
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()
	var proxyRequests atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { proxyRequests.Add(1) }))
	defer proxy.Close()
	t.Setenv("HTTP_PROXY", proxy.URL)
	t.Setenv("HTTPS_PROXY", proxy.URL)
	t.Setenv("ALL_PROXY", proxy.URL)
	client, err := NewClient(server.URL + "/v1")
	if err != nil {
		t.Fatal(err)
	}
	voices, err := client.ListVoices(context.Background())
	if err != nil || len(voices) != 2 || voices[0].PreviewURL != "" {
		t.Fatalf("voices: %v %v", voices, err)
	}
	matches, err := client.SearchVoices(context.Background(), "HEART", 1)
	if err != nil || len(matches) != 1 {
		t.Fatalf("search: %v %v", matches, err)
	}
	if _, err = client.GetVoice(context.Background(), "am_michael"); err != nil {
		t.Fatal(err)
	}
	if _, err = client.GetVoice(context.Background(), "missing"); err == nil {
		t.Fatal("accepted missing voice")
	}
	data, err := client.ConvertTTS(context.Background(), Request{Model: "kokoro", Input: "synthetic local text", Voice: "af_heart", ResponseFormat: "mp3", Speed: 1})
	if err != nil || string(data) != "synthetic-audio" {
		t.Fatalf("speech: %q %v", data, err)
	}
	if requests.Load() != 5 || proxyRequests.Load() != 0 {
		t.Fatalf("requests=%d proxy=%d", requests.Load(), proxyRequests.Load())
	}
}

func TestRedirectsAndErrorsDoNotLeakText(t *testing.T) {
	var targetRequests atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { targetRequests.Add(1) }))
	defer target.Close()
	for _, code := range []int{http.StatusTemporaryRedirect, http.StatusBadRequest} {
		t.Run(http.StatusText(code), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Location", target.URL)
				w.WriteHeader(code)
				_, _ = io.WriteString(w, "synthetic private text")
			}))
			defer server.Close()
			client, _ := NewClient(server.URL)
			_, err := client.ConvertTTS(context.Background(), Request{Input: "synthetic private text"})
			if err == nil || strings.Contains(err.Error(), "synthetic private text") {
				t.Fatalf("unsafe error: %v", err)
			}
		})
	}
	if targetRequests.Load() != 0 {
		t.Fatal("followed a redirect")
	}
}

func TestRequestCancellation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	defer server.Close()
	client, _ := NewClient(server.URL)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := client.ListVoices(ctx); err == nil {
		t.Fatal("ignored cancellation")
	}
}

func TestLegacyVoiceList(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"voices":["af_heart"]}`)
	}))
	defer server.Close()
	client, _ := NewClient(server.URL)
	voices, err := client.ListVoices(context.Background())
	if err != nil || len(voices) != 1 || voices[0].VoiceID != "af_heart" {
		t.Fatalf("legacy voices: %v %v", voices, err)
	}
}

func TestSpeechRequestsMatchStreamMode(t *testing.T) {
	for _, stream := range []bool{true, false} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var payload struct{ Stream *bool }
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || payload.Stream == nil || *payload.Stream != stream {
				t.Errorf("expected explicit stream=%t, got %+v, %v", stream, payload, err)
			}
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = io.WriteString(w, "mp3")
		}))
		defer server.Close()
		client, _ := NewClient(server.URL)
		if stream {
			body, err := client.StreamTTS(t.Context(), Request{})
			if err != nil {
				t.Fatal(err)
			}
			_ = body.Close()
		} else if _, err := client.ConvertTTS(t.Context(), Request{}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSpeechDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		code                    int
		contentType, body, want string
	}{
		{400, "application/json", "private text", "sag voices --provider local"},
		{404, "text/plain", "private text", "--base-url"},
		{200, "audio/mpeg", "", "empty"},
		{200, "audio/wav", "private text", "MP3"},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", tc.contentType)
			w.WriteHeader(tc.code)
			_, _ = io.WriteString(w, tc.body)
		}))
		client, _ := NewClient(server.URL)
		_, err := client.ConvertTTS(t.Context(), Request{Input: "private text"})
		server.Close()
		if err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "private text") {
			t.Errorf("expected %q, got %v", tc.want, err)
		}
	}
}

func TestStoppedServerHint(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	server.Close()
	client, _ := NewClient(server.URL)
	_, err := client.ListVoices(t.Context())
	if err == nil || !strings.Contains(err.Error(), "Kokoro-FastAPI") || !strings.Contains(err.Error(), "--base-url") {
		t.Fatalf("missing setup hint: %v", err)
	}
}
