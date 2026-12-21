package elevenlabs

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"strings"
)

// A timed conversion can contain hours of audio in one JSON string. Let
// encoding/json parse the metadata on either side of that field, and stream
// only the base64 value. Streaming endpoints already send small JSON chunks.
type timedConversion struct {
	audio     io.Reader
	rest      *bufio.Reader
	alignment map[string]json.RawMessage
	out       io.Writer
	done      bool
}

func readTimedConversion(src io.Reader, out io.Writer) (io.Reader, error) {
	dec := json.NewDecoder(src)
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, errors.New("expected timestamp object")
	}
	t := &timedConversion{out: out, alignment: map[string]json.RawMessage{"alignment": nil, "normalized_alignment": nil}}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return nil, err
		}
		if key == "audio_base64" {
			t.rest = bufio.NewReader(io.MultiReader(dec.Buffered(), src))
			for _, expected := range []byte{':', '"'} {
				for {
					b, err := t.rest.ReadByte()
					if err != nil {
						return nil, err
					}
					if b == ' ' || b == '\n' || b == '\r' || b == '\t' {
						continue
					}
					if b != expected {
						return nil, errors.New("expected audio_base64 string")
					}
					break
				}
			}
			t.audio = base64.NewDecoder(base64.StdEncoding, &audioString{src: t.rest})
			return t, nil
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return nil, err
		}
		if name, ok := key.(string); ok {
			if _, keep := t.alignment[name]; keep {
				t.alignment[name] = raw
			}
		}
	}
	return nil, errors.New("missing audio_base64 field")
}

func (t *timedConversion) Read(p []byte) (int, error) {
	if t.done {
		return 0, io.EOF
	}
	n, err := t.audio.Read(p)
	if err != io.EOF {
		return n, err
	}
	t.done = true
	// Resume at the comma or closing brace following the audio string.
	tail := json.NewDecoder(io.MultiReader(strings.NewReader(`{"audio_base64":null`), t.rest))
	var fields map[string]json.RawMessage
	if err := tail.Decode(&fields); err != nil {
		return n, err
	}
	if _, err := tail.Token(); err != io.EOF {
		return n, errors.New("unexpected data after timestamp object")
	}
	for name := range t.alignment {
		if raw, ok := fields[name]; ok {
			t.alignment[name] = raw
		}
	}
	if err := json.NewEncoder(t.out).Encode(t.alignment); err != nil {
		return n, err
	}
	return n, io.EOF
}

// audioString presents the contents of a JSON base64 string without consuming
// the next member. Of the base64 alphabet only slash may have a short escape.
type audioString struct {
	src  *bufio.Reader
	done bool
}

func (a *audioString) Read(p []byte) (int, error) {
	if a.done {
		return 0, io.EOF
	}
	for i := range p {
		b, err := a.src.ReadByte()
		if err == io.EOF {
			return i, io.ErrUnexpectedEOF
		}
		if err != nil {
			return i, err
		}
		switch b {
		case '"':
			a.done = true
			return i, io.EOF
		case '\\':
			b, err = a.src.ReadByte()
			if err != nil {
				return i, io.ErrUnexpectedEOF
			}
			if b == 'u' {
				esc := []byte(`"\u0000"`)
				if _, err := io.ReadFull(a.src, esc[3:7]); err != nil {
					return i, io.ErrUnexpectedEOF
				}
				var s string
				if json.Unmarshal(esc, &s) != nil || len(s) != 1 {
					return i, errors.New("invalid audio escape")
				}
				b = s[0]
			} else if b != '/' {
				return i, errors.New("invalid audio escape")
			}
		case '\n', '\r':
			return i, errors.New("unescaped newline in audio")
		}
		p[i] = b
	}
	return len(p), nil
}
