# Streaming and playback

## HTTP

ElevenLabs reads one complete text request. By default sag copies response chunks from `/stream` to the output file, the player, or both. `--no-stream` buffers the response before writing or playing it. WAV always takes the full conversion route. File-only WAV output copies the response incrementally by default. File-only timed conversions decode the audio into a temporary sibling file before replacing the destination. Use a writable regular path. The deprecated `--latency-tier` has no effect.

## WebSocket input

Use `--websocket` when input arrives in stages. It reads nonblank lines from stdin, a file or a text argument, sends each with a trailing space and receives audio concurrently. End input with EOF. WebSocket file output requires a regular path. sag stages the audio in the same directory until generation and playback succeed. Allow space for the generated audio, final copy and a backup of any existing recording. Existing recordings must be readable and writable. sag updates them in place to preserve access controls. If the final copy fails, use the recovery paths in the error to retrieve the completed audio and previous version. Each input line must fit in the 1 MiB scanner buffer. Use a supported Flash or Multilingual v2 model. The default is `eleven_flash_v2_5`. Use HTTP for v3 and v4.

```sh
printf 'Ready.\nGo.\n' | sag --websocket --flush -o lines.mp3
```

| WebSocket option | Effect |
| --- | --- |
| `--flush` | Generate after each line instead of waiting for more context |
| `--auto-mode` | Let the service schedule complete phrases automatically |
| `--chunk-schedule` | Comma-separated thresholds in characters, 50–500 each. Incompatible with auto mode. |
| `--inactivity-timeout` | Service idle timeout in seconds, 1–180, default 20 |
| `--ssml` | Enable SSML parsing for supported models |

Use a streaming [format](formats.md), and supply dictionary versions. Socket input cannot combine with `--no-stream`, HTTP effects, clone controls or continuity fields. [ElevenLabs documents the single-voice protocol here](https://elevenlabs.io/docs/api-reference/text-to-speech/v-1-text-to-speech-voice-id-stream-input).

## Character timestamps

`--timestamps take.jsonl` creates a separate file with mode `0600` on Unix. On Windows sag requests a user-only access list at creation. Choose a directory only you can read, especially on volumes without access controls. Choose a new path each run. Each line contains original and normalized alignment for one response chunk without the audio payload. Either alignment can be null. Treat these files like the source text. A playback failure can leave valid timing data. A failed generation can leave partial timing data.

- HTTP returns `alignment` and `normalized_alignment` with `characters`, `character_start_times_seconds` and `character_end_times_seconds`. Full conversion returns one record.
- WebSocket returns `alignment` and `normalizedAlignment` with `chars`, `charStartTimesMs` and `charDurationsMs`. Times are in milliseconds relative to the chunk.

## Playback

The macOS default `afplay` buffers audio to a temporary file. `oto` is the default elsewhere and can play MP3 incrementally. It reads a complete PCM16 WAV before playing it. For Opus playback, sag checks the macOS Core Audio Ogg format table with `afconvert -hf` before calling the service. A playback failure stops the upstream read. Use `-o` alone for file-only audio. 60db always buffers. Local Kokoro supports both modes. See [timeouts](timeouts.md) for partial files.
