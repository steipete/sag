package cmd

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

func existingRecording(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "take.mp3")
	if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func checkRecording(t *testing.T, path, want string) {
	t.Helper()
	if data, err := os.ReadFile(path); err != nil || string(data) != want {
		t.Errorf("recording = %q, %v, want %q", data, err, want)
	}
	if files, err := filepath.Glob(filepath.Join(filepath.Dir(path), ".sag-*")); err != nil || len(files) != 0 {
		t.Errorf("unexpected staging files: %v, %v", files, err)
	}
}

func TestHTTPInterruptedRecording(t *testing.T) {
	for _, tc := range []struct {
		name, route, prefix string
	}{
		{"stream", "/stream", "partial"},
		{"wav", "", "RIFF"},
		{"timestamps", "/stream/with-timestamps", `{"audio_base64":"YQ=="}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/v1/text-to-speech/id"+tc.route {
					t.Error(r.URL)
				}
				w.Header().Set("Content-Length", "1000")
				_, _ = io.WriteString(w, tc.prefix)
				w.(http.Flusher).Flush()
			}))
			defer srv.Close()
			path := existingRecording(t)
			args := []string{"speak", "--voice-id", "id", "-o", path, "hello"}
			switch tc.name {
			case "wav":
				args = append(args, "--format", "wav_24000")
			case "timestamps":
				args = append(args, "--timestamps", path+".jsonl")
			}
			_, err := executeFixture(t, srv.URL, args...)
			if !errors.Is(err, io.ErrUnexpectedEOF) {
				t.Fatalf("expected interrupted response, got %v", err)
			}
			checkRecording(t, path, "original")
		})
	}
}

func TestHTTPRecordingLateProtocolError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		conn, rw, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer func() { _ = conn.Close() }()
		// A status cannot change after a 200. Fail HTTP framing after valid audio.
		_, _ = rw.WriteString("HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n5\r\naudio\r\ninvalid\r\n")
		if err := rw.Flush(); err != nil {
			t.Error(err)
		}
	}))
	defer srv.Close()
	path := existingRecording(t)
	_, err := executeFixture(t, srv.URL, "speak", "--voice-id", "id", "-o", path, "hello")
	if err == nil || !strings.Contains(err.Error(), "chunk") {
		t.Fatalf("expected a chunk framing error, got %v", err)
	}
	checkRecording(t, path, "original")
}

func TestHTTPRecordingPlaysBeforeEOF(t *testing.T) {
	path := existingRecording(t)
	heard := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "one")
		w.(http.Flusher).Flush()
		select {
		case <-heard:
			_, _ = io.WriteString(w, "two")
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
			t.Error("player waited for the complete response")
		}
	}))
	defer srv.Close()
	original := playToSpeakers
	defer func() { playToSpeakers = original }()
	t.Setenv("SAG_PLAYER", "")
	playToSpeakers = func(_ context.Context, r io.Reader) error {
		first := make([]byte, 3)
		if _, err := io.ReadFull(r, first); err != nil || string(first) != "one" {
			t.Errorf("first chunk: %q, %v", first, err)
		}
		if data, err := os.ReadFile(path); err != nil || string(data) != "original" {
			t.Errorf("destination changed during playback: %q, %v", data, err)
		}
		close(heard)
		rest, err := io.ReadAll(r)
		if string(rest) != "two" {
			t.Errorf("last chunk: %q", rest)
		}
		return err
	}
	if _, err := executeFixture(t, srv.URL, "speak", "--voice-id", "id", "-o", path, "--play", "hello"); err != nil {
		t.Fatal(err)
	}
	checkRecording(t, path, "onetwo")
}

func TestHTTPRecordingInterrupt(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("os.Interrupt cannot be sent to a Windows process")
	}
	// Deliver a real Ctrl-C only to the child, after its first write.
	if os.Getenv("SAG_TEST_INTERRUPT") == "1" {
		path := existingRecording(t)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.WriteString(w, "first")
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		}))
		defer srv.Close()
		t.Setenv("SAG_PLAYER", "")
		playToSpeakers = func(ctx context.Context, r io.Reader) error {
			if _, err := io.CopyN(io.Discard, r, 5); err != nil {
				return err
			}
			p, err := os.FindProcess(os.Getpid())
			if err != nil {
				return err
			}
			if err := p.Signal(os.Interrupt); err != nil {
				return err
			}
			<-ctx.Done()
			return ctx.Err()
		}
		_, err := executeFixture(t, srv.URL, "speak", "--voice-id", "id", "--timeout", "5s", "--play", "-o", path, "hello")
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected Ctrl-C to cancel the request, got %v", err)
		}
		checkRecording(t, path, "original")
		return
	}
	child := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestHTTPRecordingInterrupt$")
	child.Env = append(os.Environ(), "SAG_TEST_INTERRUPT=1", "TMPDIR="+t.TempDir())
	if out, err := child.CombinedOutput(); err != nil {
		t.Fatalf("interrupt: %v\n%s", err, out)
	}
}

type diskFullOnce struct {
	recordingWriter
	full bool
}

func (w *diskFullOnce) Write(p []byte) (int, error) {
	if w.full && len(p) > 3 {
		w.full = false
		n, err := w.recordingWriter.Write(p[:3])
		if err != nil {
			return n, err
		}
		return n, syscall.ENOSPC
	}
	return w.recordingWriter.Write(p)
}

func TestRecordingFullDisk(t *testing.T) {
	t.Run("during download", func(t *testing.T) {
		path := existingRecording(t)
		stage, err := stageAudioOutput(path, recordingOptions{})
		if err != nil {
			t.Fatal(err)
		}
		_, err = io.Copy(&diskFullOnce{stage, true}, strings.NewReader("audio"))
		if err := stage.finish(t.Context(), err); !errors.Is(err, syscall.ENOSPC) || !strings.Contains(err.Error(), "discarded") {
			t.Fatal(err)
		}
		checkRecording(t, path, "original")
	})
	t.Run("during final copy", func(t *testing.T) {
		path := existingRecording(t)
		stage, err := stageAudioOutput(path, recordingOptions{})
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = stage.finish(t.Context(), context.Canceled) }()
		backup, err := stage.backupRecording()
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = backup.Close() }()
		err = replaceRecording(t.Context(), &diskFullOnce{stage.destination, true}, strings.NewReader("longer audio"), backup)
		if !errors.Is(err, syscall.ENOSPC) {
			t.Fatal(err)
		}
		if data, err := os.ReadFile(path); err != nil || string(data) != "original" {
			t.Fatalf("failed to restore original: %q, %v", data, err)
		}
	})
}

type cancelOnSync struct {
	recordingWriter
	cancel context.CancelFunc
}

func (w cancelOnSync) Sync() error {
	w.cancel()
	return w.recordingWriter.Sync()
}

func TestRecordingCanceledDuringSave(t *testing.T) {
	path := existingRecording(t)
	stage, err := stageAudioOutput(path, recordingOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = stage.finish(t.Context(), context.Canceled) }()
	backup, err := stage.backupRecording()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = backup.Close() }()
	for _, beforeCopy := range []bool{true, false} {
		ctx, cancel := context.WithCancel(t.Context())
		if beforeCopy {
			cancel()
		}
		src := strings.NewReader("new")
		err := replaceRecording(ctx, cancelOnSync{stage.destination, cancel}, src, backup)
		cancel()
		if !errors.Is(err, context.Canceled) || beforeCopy && src.Len() != 3 {
			t.Fatalf("before copy = %t, unread = %d, error = %v", beforeCopy, src.Len(), err)
		}
		if got, err := os.ReadFile(path); err != nil || string(got) != "original" {
			t.Fatalf("recording after interrupt: %q, %v", got, err)
		}
	}
}

func TestHTTPRecordingSymlink(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "new")
	}))
	defer srv.Close()
	path := existingRecording(t)
	link := path + ".link"
	if err := os.Symlink(filepath.Base(path), link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	for _, existing := range []bool{true, false} {
		if !existing {
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := executeFixture(t, srv.URL, "speak", "--voice-id", "id", "-o", link, "hello"); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Readlink(link); err != nil {
			t.Fatal(err)
		}
		checkRecording(t, path, "new")
	}
}

func TestHTTPNewRecordingPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix mode bits")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "audio")
	}))
	defer srv.Close()
	for _, tc := range []struct {
		flag string
		mode os.FileMode
	}{{"--stream", 0666}, {"--no-stream", 0644}} {
		path := filepath.Join(t.TempDir(), "new.mp3")
		// Compare with a file created under the same umask.
		if err := os.WriteFile(path+".ref", nil, tc.mode); err != nil {
			t.Fatal(err)
		}
		want, err := os.Stat(path + ".ref")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := executeFixture(t, srv.URL, "speak", "--voice-id", "id", tc.flag, "-o", path, "hello"); err != nil {
			t.Fatal(err)
		}
		if got, err := os.Stat(path); err != nil || got.Mode().Perm() != want.Mode().Perm() {
			t.Errorf("%s: got %v, %v, want %v", tc.flag, got, err, want.Mode().Perm())
		}
	}
}

func TestDirectAudioSinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix descriptor paths and named pipes")
	}
	fifo := filepath.Join(t.TempDir(), "pipe")
	if out, err := exec.CommandContext(t.Context(), "mkfifo", fifo).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	reader, err := os.OpenFile(fifo, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reader.Close() }()
	_, err = streamAndPlay(t.Context(), speakOptions{outputPath: fifo}, func(context.Context) (io.ReadCloser, error) {
		return io.NopCloser(strings.NewReader("audio")), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	data := make([]byte, 5)
	if _, err := io.ReadFull(reader, data); err != nil || string(data) != "audio" {
		t.Fatalf("pipe received %q, %v", data, err)
	}
	for _, path := range []string{fifo, os.DevNull, "/dev/stdout", "/dev/fd/1"} {
		if file, err := stageAudioOutput(path, recordingOptions{createMode: 0666}); err != nil || file != nil {
			t.Errorf("expected direct output for %q: %v, %v", path, file, err)
		}
		if _, err := stageAudioOutput(path, recordingOptions{regularOnly: true}); err == nil {
			t.Errorf("accepted %q as regular output", path)
		}
	}
}

func TestRedirectedStdoutPreservesAppend(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix stdout paths")
	}
	path := existingRecording(t)
	out, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = out
	defer func() { os.Stdout = old; _ = out.Close() }()
	_, err = streamAndPlay(t.Context(), speakOptions{outputPath: "/dev/stdout"}, func(context.Context) (io.ReadCloser, error) {
		return io.NopCloser(strings.NewReader("audio")), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := out.WriteString("end"); err != nil {
		t.Fatal(err)
	}
	checkRecording(t, path, "originalaudioend")
}
