# Speaking text

`sag speak [flags] [text]` reads a file with `-f, --input-file`, otherwise joins arguments with spaces, otherwise reads piped stdin. `-f -` selects stdin explicitly. Use `sag speak` when the first word could be a subcommand. See [configuration](configuration.md) for global flags.

## Voice and output

| Flag | Behavior |
| --- | --- |
| `-v, --voice` | Name or ID. Quote `'?'` to list voices. |
| `--voice-id` | Explicit ID, skipping name lookup |
| `--model-id` | ElevenLabs defaults to `eleven_v3` for HTTP or `eleven_flash_v2_5` for WebSocket. Local defaults to `kokoro`. |
| `-o, --output` | Save audio and disable playback unless `--play` is given |
| `--format` | Override [extension inference](formats.md) |
| `--play`, `--no-play` | Enable or disable speakers. With playback disabled, supply an output file. |
| `--player` | `auto`, `afplay` or `oto` |
| `--stream`, `--no-stream` | HTTP streaming or buffered conversion subject to [provider](providers.md) and format restrictions |
| `--timeout` | Generation deadline such as `45s`, `2m` or `0` |
| `--metrics` | Write character count, bytes, duration and available request metadata to stderr |

## Delivery

`--speed` takes a multiplier. Positive `-r, --rate` overrides speed with words per minute divided by 175. ElevenLabs accepts 0.7–1.2 (123–210 wpm) where speed is supported. The default `eleven_v3` and both v4 models have no speed control. Select `--model-id eleven_multilingual_v2` for rate or speed. The other providers accept 0.5–2.0.

`--stability` and `--similarity` (alias `--similarity-boost`) use 0–1. For `eleven_v3` use stability 0, 0.5 or 1 and omit similarity. `--style` takes 0–1. `--speaker-boost` and `--no-speaker-boost` explicitly select a boolean. See [models](models.md) for supported settings. Unset ElevenLabs sliders retain server defaults.

## ElevenLabs requests

| Flag | Behavior |
| --- | --- |
| `--lang` | Two- or three-letter language ID listed by `sag models`. Multilingual v2 detects language automatically, so sag warns and omits the hint. |
| `--normalize` | `auto`, `on` or `off` for text normalization. Availability depends on the model and plan. |
| `--seed` | Integer 0–4294967295 for best-effort repeatability |
| `--timestamps` | New JSONL output path for [alignment](streaming.md) |
| `--previous-text`, `--next-text` | Neighboring text for continuity |
| `--previous-request-id`, `--next-request-id` | Repeat each up to three times with IDs from `--metrics`. Use text or IDs on each side. Use the same model for related clips. Request IDs are unavailable with `eleven_v3` and zero retention. |
| `--dictionary` | Repeat up to three times in priority order. Use `ID:VERSION` from `sag dictionaries`. HTTP also accepts `ID` for the latest version. |
| `--no-logging` | Request enterprise zero retention. Local output files and metrics remain your responsibility. |
| `--use-pvc-as-ivc` | Request the instant variant of a professional voice |
| `--clone-strength` | 0–1 for a professional clone fine-tuned for the selected v4 model |
| `--latency-tier` | Deprecated. Values 0–4 are accepted and ignored. Choose a low-latency model instead. |

```sh
sag --model-id eleven_multilingual_v2 --previous-text "Ready?" --next-text "Done." --speed 1.1 --style 0.1 --speaker-boost --seed 42 --normalize auto --metrics -o middle.mp3 "Go."
```

## Speech effects

Run `sag effects` to list current IDs. Set `--filter-preset`, `--environment` or `--background-noise` with the matching ID. `--distance` and `--send-level` range from 0 to 1. Send level requires an environment. `--pan` ranges from -1 to 1. Nonzero pan or audible reverb produces stereo, which excludes raw PCM and G.711.

For WebSocket options see [streaming](streaming.md). For accepted compatibility flags see [macOS say](say-compatibility.md).
