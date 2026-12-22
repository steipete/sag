package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/steipete/sag/internal/elevenlabs"
)

type elevenOptions struct {
	previousText, nextText      string
	previousIDs, nextIDs, dicts []string
	timestamps                  string
	noLogging, pvc              bool
	clone                       float64
	effects                     elevenlabs.AudioEffects
	sendLevel                   float64
	websocket                   bool
	socket                      elevenlabs.SocketOptions
}

func (o *elevenOptions) flags(f *pflag.FlagSet) {
	f.StringVar(&o.previousText, "previous-text", "", "Text before this clip")
	f.StringVar(&o.nextText, "next-text", "", "Text after this clip")
	f.StringArrayVar(&o.previousIDs, "previous-request-id", nil, "Earlier request ID (repeat up to three times)")
	f.StringArrayVar(&o.nextIDs, "next-request-id", nil, "Later request ID (repeat up to three times)")
	f.StringArrayVar(&o.dicts, "dictionary", nil, "Pronunciation dictionary ID[:VERSION] (repeat up to three times)")
	f.StringVar(&o.timestamps, "timestamps", "", "Write original and normalized character alignment to a new JSONL file")
	f.BoolVar(&o.noLogging, "no-logging", false, "Request enterprise zero retention (disables request stitching)")
	f.BoolVar(&o.pvc, "use-pvc-as-ivc", false, "Use the instant version of a professional voice")
	f.Float64Var(&o.clone, "clone-strength", 0, "Professional clone strength on a matching v4 model (0..1)")
	f.StringVar(&o.effects.Filter, "filter-preset", "", "Speech filter ID from sag effects")
	f.StringVar(&o.effects.Environment, "environment", "", "Reverb environment ID from sag effects")
	f.StringVar(&o.effects.Background, "background-noise", "", "Background noise ID from sag effects")
	f.Float64Var(&o.effects.Distance, "distance", 0, "Perceived microphone distance (0..1)")
	f.Float64Var(&o.sendLevel, "send-level", 1, "Reverb send level (0..1)")
	f.Float64Var(&o.effects.Pan, "pan", 0, "Stereo voice pan (-1..1)")
	f.BoolVar(&o.websocket, "websocket", false, "Stream input lines to ElevenLabs (defaults to eleven_flash_v2_5)")
	f.BoolVar(&o.socket.Auto, "auto-mode", false, "WebSocket automatic generation for complete phrases")
	f.BoolVar(&o.socket.SSML, "ssml", false, "Enable WebSocket SSML parsing")
	f.BoolVar(&o.socket.Flush, "flush", false, "Flush generation after each WebSocket line")
	f.IntVar(&o.socket.Inactivity, "inactivity-timeout", 20, "WebSocket idle timeout in seconds (1..180)")
	f.IntSliceVar(&o.socket.Schedule, "chunk-schedule", nil, "WebSocket generation thresholds in characters (50..500 each)")
}

func changedAny(f *pflag.FlagSet, names ...string) bool {
	for _, name := range names {
		if f.Changed(name) {
			return true
		}
	}
	return false
}

func (o elevenOptions) configure(f *pflag.FlagSet, r *elevenlabs.TTSRequest) error {
	if len(o.previousIDs) > 3 || len(o.nextIDs) > 3 || len(o.dicts) > 3 {
		return errors.New("at most 3 previous IDs, 3 next IDs and 3 dictionaries are allowed")
	}
	for _, ids := range [][]string{o.previousIDs, o.nextIDs} {
		for _, id := range ids {
			if strings.TrimSpace(id) == "" {
				return errors.New("empty request ID")
			}
		}
	}
	if len(o.previousIDs)+len(o.nextIDs) > 0 {
		if r.ModelID == "eleven_v3" || o.noLogging {
			return errors.New("request stitching is unavailable with eleven_v3 or --no-logging")
		}
		if o.previousText != "" && len(o.previousIDs) > 0 || o.nextText != "" && len(o.nextIDs) > 0 {
			return errors.New("choose text or request IDs for each side of the clip")
		}
	}
	r.PreviousText, r.NextText = o.previousText, o.nextText
	r.PreviousIDs, r.NextIDs = o.previousIDs, o.nextIDs
	r.NoLogging = o.noLogging
	for _, d := range o.dicts {
		id, version, hasVersion := strings.Cut(d, ":")
		if strings.TrimSpace(id) == "" || (hasVersion || o.websocket) && strings.TrimSpace(version) == "" || strings.Contains(version, ":") {
			return errors.New("use --dictionary ID[:VERSION] (VERSION required for WebSocket)")
		}
		r.Dictionaries = append(r.Dictionaries, elevenlabs.Locator{ID: id, Version: version})
	}
	if f.Changed("use-pvc-as-ivc") {
		r.UsePVCAsIVC = &o.pvc
	}
	if f.Changed("clone-strength") {
		if !strings.HasPrefix(r.ModelID, "eleven_v4") || o.pvc || !unitRange(o.clone) {
			return errors.New("--clone-strength requires a v4 professional voice and a value in 0..1")
		}
		r.VoiceSettings.CloneStrength = &o.clone
	}
	if changedAny(f, "filter-preset", "environment", "background-noise", "pan", "distance", "send-level") {
		if !unitRange(o.effects.Distance) || !unitRange(math.Abs(o.effects.Pan)) || !unitRange(o.sendLevel) {
			return errors.New("distance and send-level must be in 0..1 and pan in -1..1")
		}
		if f.Changed("send-level") {
			if o.effects.Environment == "" {
				return errors.New("--send-level requires --environment")
			}
			o.effects.Send = &o.sendLevel
		}
		stereo := o.effects.Pan != 0 || o.effects.Environment != "" && o.sendLevel > 0
		if stereo && rawFormat(r.OutputFormat) {
			return errors.New("pan and reverb require a stereo-capable format")
		}
		r.Effects = &o.effects
	}
	if !o.websocket {
		if changedAny(f, "auto-mode", "ssml", "flush", "inactivity-timeout", "chunk-schedule") {
			return errors.New("socket controls require --websocket")
		}
		return nil
	}
	if strings.HasPrefix(r.ModelID, "eleven_v3") || strings.HasPrefix(r.ModelID, "eleven_v4") {
		return errors.New("use HTTP for v3/v4 or --websocket with Flash or Multilingual v2")
	}
	if r.Effects != nil || r.UsePVCAsIVC != nil || o.previousText != "" || o.nextText != "" || len(o.previousIDs)+len(o.nextIDs) > 0 {
		return errors.New("effects, PVC conversion and stitching require HTTP")
	}
	if o.socket.Inactivity < 1 || o.socket.Inactivity > 180 {
		return errors.New("--inactivity-timeout must be in 1..180")
	}
	if o.socket.Auto && len(o.socket.Schedule) > 0 {
		return errors.New("--auto-mode disables --chunk-schedule")
	}
	for _, n := range o.socket.Schedule {
		if n < 50 || n > 500 {
			return errors.New("--chunk-schedule thresholds must be in 50..500")
		}
	}
	return nil
}

func rawFormat(format string) bool {
	return strings.HasPrefix(format, "pcm_") || strings.HasPrefix(format, "ulaw_") || strings.HasPrefix(format, "alaw_")
}

func unitRange(n float64) bool { return n >= 0 && n <= 1 }

func buildElevenLabsTTSRequest(cmd *cobra.Command, o speakOptions, text string) (elevenlabs.TTSRequest, error) {
	var empty elevenlabs.TTSRequest
	f := cmd.Flags()
	if strings.TrimSpace(o.modelID) == "" || strings.TrimSpace(o.outputFmt) == "" {
		return empty, errors.New("model and format must not be empty")
	}
	if !o.websocket && strings.TrimSpace(text) == "" {
		return empty, errors.New("empty text")
	}
	v4 := strings.HasPrefix(o.modelID, "eleven_v4")
	v := &elevenlabs.VoiceSettings{}
	v3 := o.modelID == "eleven_v3"
	if (v4 || v3) && changedAny(f, "speed", "rate") {
		return empty, fmt.Errorf("%s does not support --speed or --rate, try --model-id eleven_multilingual_v2", o.modelID)
	}
	if !v4 && !v3 {
		if !(o.speed >= 0.7 && o.speed <= 1.2) {
			return empty, errors.New("ElevenLabs speed must be between 0.7 and 1.2 (123..210 wpm)")
		}
		if changedAny(f, "speed", "rate") {
			v.Speed = &o.speed
		}
	}
	if f.Changed("stability") {
		if !unitRange(o.stability) {
			return empty, errors.New("stability must be between 0 and 1")
		}
		if o.modelID == "eleven_v3" && o.stability != 0 && o.stability != 0.5 && o.stability != 1 {
			return empty, errors.New("for eleven_v3, stability must be one of 0.0, 0.5, 1.0")
		}
		v.Stability = &o.stability
	}
	if changedAny(f, "similarity", "similarity-boost") {
		if v3 {
			return empty, errors.New("eleven_v3 does not support --similarity, try --model-id eleven_v4")
		}
		if !unitRange(o.similarity) {
			return empty, errors.New("similarity must be between 0 and 1")
		}
		v.SimilarityBoost = &o.similarity
	}
	if f.Changed("style") {
		if !unitRange(o.style) {
			return empty, errors.New("style must be between 0 and 1")
		}
		v.Style = &o.style
	}
	if f.Changed("speaker-boost") && f.Changed("no-speaker-boost") {
		return empty, errors.New("choose only one of --speaker-boost or --no-speaker-boost")
	}
	if changedAny(f, "speaker-boost", "no-speaker-boost") {
		boost := o.speakerBoost
		if f.Changed("no-speaker-boost") {
			boost = !o.noSpeakerBoost
		}
		v.UseSpeakerBoost = &boost
	}
	if o.latencyTier < 0 || o.latencyTier > 4 {
		return empty, errors.New("--latency-tier must be in 0..4")
	}
	r := elevenlabs.TTSRequest{Text: text, ModelID: o.modelID, OutputFormat: o.outputFmt, VoiceSettings: v}
	if f.Changed("seed") {
		if o.seed > math.MaxUint32 {
			return empty, errors.New("seed must be between 0 and 4294967295")
		}
		seed := uint32(o.seed)
		r.Seed = &seed
	}
	if f.Changed("normalize") {
		r.ApplyTextNormalization = strings.ToLower(strings.TrimSpace(o.normalize))
		switch r.ApplyTextNormalization {
		case "auto", "on", "off":
		default:
			return empty, errors.New("normalize must be one of: auto, on, off")
		}
	}
	if f.Changed("lang") {
		code := strings.ToLower(strings.TrimSpace(o.lang))
		if (len(code) != 2 && len(code) != 3) || strings.IndexFunc(code, func(r rune) bool { return r < 'a' || r > 'z' }) >= 0 {
			return empty, errors.New("lang must be a 2- or 3-letter code from sag models")
		}
		if o.modelID == "eleven_multilingual_v2" {
			cmd.PrintErrln("warning: eleven_multilingual_v2 detects language automatically, ignoring --lang")
		} else {
			r.LanguageCode = code
		}
	}
	if err := o.configure(f, &r); err != nil {
		return empty, err
	}
	if *v == (elevenlabs.VoiceSettings{}) {
		r.VoiceSettings = nil
	}
	return r, nil
}

// Avoid a metadata round trip for ordinary speech and permit TTS-only keys.
func checkModel(ctx context.Context, client *elevenlabs.Client, r elevenlabs.TTSRequest) error {
	size := utf8.RuneCountInString(r.Text)
	v := r.VoiceSettings
	if size <= 5000 && (v == nil || v.Style == nil && v.UseSpeakerBoost == nil) && r.LanguageCode == "" {
		return nil
	}
	lookup, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	models, err := client.Models(lookup)
	if err != nil {
		// A TTS-only key or proxy can still synthesize without the catalog.
		return ctx.Err()
	}
	for _, m := range models {
		if m.ID != r.ModelID {
			continue
		}
		if m.Limit > 0 && size > m.Limit {
			return fmt.Errorf("%s accepts up to %d characters, got %d", m.ID, m.Limit, size)
		}
		if v != nil && v.Style != nil && m.Style != nil && !*m.Style {
			return fmt.Errorf("%s does not support style", m.ID)
		}
		if v != nil && v.UseSpeakerBoost != nil && *v.UseSpeakerBoost && m.Boost != nil && !*m.Boost {
			return fmt.Errorf("%s does not support speaker boost", m.ID)
		}
		if r.LanguageCode != "" && len(m.Languages) > 0 {
			for _, lang := range m.Languages {
				if lang.ID == r.LanguageCode {
					return nil
				}
			}
			return fmt.Errorf("%s does not list language %s", m.ID, r.LanguageCode)
		}
		break
	}
	return nil
}

func canPlayOpus(ctx context.Context, player string) bool {
	choice := playerChoice(player)
	if runtime.GOOS != "darwin" || (choice != "" && choice != "auto" && choice != "afplay") {
		return false
	}
	// afconvert prints Core Audio's actual format table to stderr and exits 2 for help.
	table, _ := exec.CommandContext(ctx, "/usr/bin/afconvert", "-hf").CombinedOutput()
	return hasOggOpus(string(table))
}

func hasOggOpus(table string) bool {
	_, formats, found := strings.Cut(table, "'Oggf'")
	if !found {
		return false
	}
	_, formats, _ = strings.Cut(formats, "\n")
	line, _, _ := strings.Cut(formats, "\n")
	return strings.Contains(line, "'opus'")
}

func runElevenLabs(ctx context.Context, cmd *cobra.Command, client *elevenlabs.Client, o speakOptions, text string, input io.Reader) (err error) {
	if !o.play && o.outputPath == "" {
		return errors.New("nothing to do: enable --play or provide --output")
	}
	if o.websocket && !cmd.Flags().Changed("model-id") {
		o.modelID = "eleven_flash_v2_5"
	}
	if o.outputFmt == "wav" {
		o.outputFmt = "wav_44100"
	}
	if o.websocket && (!o.stream || elevenlabs.RequiresConversion(o.outputFmt)) {
		return errors.New("--websocket requires streaming and a streaming output format")
	}
	// The WAV endpoint returns a complete file. A file-only caller can still
	// copy its HTTP body incrementally instead of allocating the entire recording.
	if elevenlabs.RequiresConversion(o.outputFmt) && o.play {
		o.stream = false
	}
	if o.play && (rawFormat(o.outputFmt) || strings.HasPrefix(o.outputFmt, "opus_") && !canPlayOpus(ctx, o.player)) {
		return errors.New("unsupported playback format for this player: save with -o and --no-play, or use MP3 or WAV")
	}
	r, err := buildElevenLabsTTSRequest(cmd, o, text)
	if err != nil {
		return err
	}
	if err := checkModel(ctx, client, r); err != nil {
		return err
	}
	if o.timestamps != "" {
		if err := os.MkdirAll(filepath.Dir(o.timestamps), 0755); err != nil {
			return err
		}
		var file *os.File
		file, err = createPrivateFile(o.timestamps)
		if err != nil {
			return fmt.Errorf("create new timestamp file: %w", err)
		}
		defer func() {
			// A player can fail after the recording and alignment were saved.
			info, statErr := file.Stat()
			err = errors.Join(err, statErr, file.Close())
			if err != nil && statErr == nil && info.Size() == 0 {
				if current, e := os.Stat(o.timestamps); e == nil && os.SameFile(current, info) {
					_ = os.Remove(o.timestamps)
				}
			}
		}()
		if target, statErr := os.Stat(o.outputPath); statErr == nil {
			info, statErr := file.Stat()
			if statErr != nil {
				return statErr
			}
			if os.SameFile(target, info) {
				return errors.New("use different paths for timestamps and audio")
			}
		}
		r.Timing = file
	}
	chars := utf8.RuneCountInString(text)
	o.socket.Characters = &chars
	var headers http.Header
	r.Headers = &headers
	start := time.Now()
	var count int64
	timedDownload := !o.play && o.timestamps != "" && (!o.stream || elevenlabs.RequiresConversion(o.outputFmt))
	if o.stream || timedDownload {
		if o.websocket || timedDownload {
			o.recording.regularOnly = true
		} else {
			o.recording.createMode = 0666
		}
		count, err = streamAndPlay(ctx, o, func(ctx context.Context) (io.ReadCloser, error) {
			if o.websocket {
				return client.StreamInput(ctx, o.voiceID, r, input, o.socket)
			}
			return client.OpenTTS(ctx, o.voiceID, r, o.stream)
		})
	} else {
		count, err = convertAndPlay(ctx, o, func(ctx context.Context) ([]byte, error) { return client.ConvertTTS(ctx, o.voiceID, r) })
	}
	if err == nil && o.metrics {
		fmt.Fprintf(os.Stderr, "metrics: chars=%d bytes=%d provider=elevenlabs model=%s voice=%s stream=%t latencyTier=0 dur=%s %s\n", chars, count, o.modelID, o.voiceID, o.stream, time.Since(start).Truncate(time.Millisecond), elevenlabs.Metrics(headers))
	}
	return err
}
