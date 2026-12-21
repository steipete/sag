package elevenlabs

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"
)

func TestIncrementalTimedConversion(t *testing.T) {
	// Read one block before the response trailer or the rest of the audio.
	const n = 1 << 20
	source := strings.NewReader(`{"alignment":{"characters":["a"]},"audio_base64" : "` + strings.Repeat("YWJj", n) + `","normalized_alignment":{"characters":["A"]}}`)
	var timing bytes.Buffer
	r, err := readTimedConversion(source, &timing)
	if err != nil {
		t.Fatal(err)
	}
	first := make([]byte, 3000)
	if _, err := io.ReadFull(r, first); err != nil || !bytes.Equal(first, bytes.Repeat([]byte("abc"), 1000)) {
		t.Fatal(err)
	}
	if source.Len() < 3*n || timing.Len() != 0 {
		t.Fatal("buffered the response before yielding audio")
	}
	count, err := io.Copy(io.Discard, r)
	if err != nil || count+int64(len(first)) != 3*n {
		t.Fatal(count, err)
	}
	var row map[string]json.RawMessage
	if err := json.Unmarshal(timing.Bytes(), &row); err != nil || len(row) != 2 || string(row["alignment"]) != `{"characters":["a"]}` || string(row["normalized_alignment"]) != `{"characters":["A"]}` {
		t.Fatal(timing.String(), err)
	}
}

func TestTimedConversionEscapesAndTruncation(t *testing.T) {
	r, err := readTimedConversion(strings.NewReader(`{"audio_base64":"\/\u002f8="}`), io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(r)
	if err != nil || !bytes.Equal(data, []byte{255, 255}) {
		t.Fatal(data, err)
	}
	for _, body := range []string{`{"audio_base64":"YWJj`, `{"audio_base64":"YWJj"`, `{"audio_base64":"YWJj"}[]`, `{"audio_base64":"YWJj\`, `{"audio_base64":"YWJj\u00"`, `{"audio_base64":null}`, `{"audio_base64":"YWJj\t"}`, `{"audio_base64":"YWJj","alignment":`} {
		r, err := readTimedConversion(strings.NewReader(body), io.Discard)
		if err == nil {
			_, err = io.Copy(io.Discard, r)
		}
		if err == nil {
			t.Errorf("accepted %q", body)
		}
	}
}
