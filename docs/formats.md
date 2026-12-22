# Output formats

For [local Kokoro](providers.md#local-kokoro), use `.mp3` or `--format mp3`. IDs such as `mp3_44100_128` still select MP3 but warn because the server controls the sample rate and bitrate. 60db supplies 48 kHz WAV.

For ElevenLabs, `--format` takes an output ID and overrides the extension. The default and unrecognized extensions use `mp3_44100_128`. `.wav` and `.wave` select `wav_44100`. `.ogg` and `.opus` select `opus_48000_64`. The `wav` shorthand selects `wav_44100`.

| Format family | Available IDs or suffixes | Playback |
| --- | --- | --- |
| MP3 | `mp3_22050_32`, `mp3_24000_48`, `mp3_44100_` plus 32, 64, 96, 128 or 192 | Speakers or file |
| WAV | `wav_` plus 8000, 16000, 22050, 24000, 32000, 44100 or 48000 | Speakers or file |
| Headerless PCM | `pcm_` plus the same seven rates | File only |
| Opus | `opus_48000_` plus 32, 64, 96, 128 or 192 | File or macOS afplay with Ogg Opus support |
| G.711 | `ulaw_8000` or `alaw_8000` | File only |

Rates are in Hz, bitrates in kbps. WAV uses HTTP full conversion. The other 21 formats are listed for HTTP streaming. Explicit IDs pass through, including new formats. Raw PCM stays headerless even when the filename ends in `.wav`. MP3 at 192 kbps requires Creator or above, and PCM or WAV at 44.1 kHz requires Pro or above. For a lower sample rate use `--format wav_24000`.

```sh
sag -o clip.wav --format wav_24000 "Hello."
ffprobe -v error -show_entries stream=codec_name,sample_rate,duration -of compact clip.wav
```

Output directories are created on demand. Audio files are overwritten. See [streaming](streaming.md) and the official [conversion](https://elevenlabs.io/docs/api-reference/text-to-speech/convert) and [streaming](https://elevenlabs.io/docs/api-reference/text-to-speech/stream) references.
