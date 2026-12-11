# sag 🗣️ — “Mac-style speech with ElevenLabs, 60db, OpenAI, or Deepgram”

One-liner TTS that works like `say`: stream to speakers by default, list voices, or save audio files.

## Local speech (separately managed runtime)

Select `--provider local` to use a local [Kokoro-FastAPI](https://github.com/remsky/Kokoro-FastAPI) runtime. Install and start that runtime separately using its documentation, download the model once, and bind it to loopback. Sag does not download models, start services, or embed an inference runtime.

```bash
sag voices --provider local
sag --provider local --base-url http://127.0.0.1:8880/v1 --voice-id af_heart "Hello locally"
sag --provider local --voice-id af_heart --speed 1.2 -o speech.mp3 "Saved locally"
```

Local mode uses `POST /v1/audio/speech` and `GET /v1/audio/voices`, with default model `kokoro` (override with `--model-id`). It supports voice IDs, MP3 playback/streaming/file output, text arguments/stdin/files, speed/rate, and the existing timeout controls. Hosted-only tuning flags are rejected. `voices --try` is unavailable; use `speak` to preview a local voice.

**Local boundary:** sag only connects to literal loopback IP addresses, disables HTTP proxies, refuses redirects, and never reads or sends hosted-provider credentials in local mode. Hostnames (including `localhost`), non-loopback IPs, URL credentials, queries and fragments are rejected. Select a trusted runtime configured for on-device synthesis and offline operation after model setup; sag cannot control that separate process's network behavior. Runtime installation, model licensing, acceleration, downloads and updates remain outside sag. No automatic fallback to a hosted provider occurs.

## Install
Homebrew (macOS):
```bash
brew install steipete/tap/sag  # auto-taps steipete/tap
```

Prebuilt binaries:
- Download Linux, macOS, and Windows archives from the [latest GitHub release](https://github.com/steipete/sag/releases/latest).
- macOS downloads require macOS 15 or later and are Developer ID signed and notarized by Peter Steinberger, so direct downloads pass Gatekeeper.
- On Linux, unpack the `linux_amd64` archive and place `sag` somewhere on your `PATH`, for example `/usr/local/bin`.

Go toolchain:
```bash
go install github.com/steipete/sag/cmd/sag@latest
```
Requires Go 1.25+.

Debian/Ubuntu source build prerequisites:
```bash
sudo apt install build-essential pkg-config libasound2-dev
```

## Configuration

`sag` supports four API-key TTS providers, an experimental ChatGPT account provider, and a separately managed local runtime:

- **ElevenLabs** — `ELEVENLABS_API_KEY` (or `--api-key`, or `--api-key-file` / `ELEVENLABS_API_KEY_FILE` / `SAG_API_KEY_FILE`)
- **OpenAI Realtime** — `OPENAI_API_KEY` (or `OPENAI_API_KEY_FILE`)
- **Deepgram Aura** — explicit `--provider deepgram`, with `DEEPGRAM_API_KEY` (or `DEEPGRAM_API_KEY_FILE`).
- **60db** (`api.60db.ai`) — `SIXTYDB_API_KEY` (or `SIXTYDB_API_KEY_FILE`)
- **Local Kokoro runtime** — explicit `--provider local`, using a loopback endpoint.
- **ChatGPT account** — explicit `--provider chatgpt`, with a separate sign-in and an installed Codex CLI.

Selection rules:
- `--provider elevenlabs|60db|openai|chatgpt|deepgram|local` explicitly selects a provider.
- With the default `--provider auto`, a configured ElevenLabs or 60db provider is used. Configuring both still requires explicit selection.
- OpenAI is auto-selected only when neither ElevenLabs nor 60db is configured; ambient OpenAI credentials do not change existing commands.
- Automatic selection requires a configured API key.

Optional ElevenLabs defaults: `ELEVENLABS_VOICE_ID` or `SAG_VOICE_ID`. Override the active provider host with `--base-url`.

60db support is intentionally narrow and follows the live API behavior:
- voice discovery merges `GET /default-voices` and `GET /myvoices`
- synthesis uses `POST /tts-synthesize`, validates every NDJSON frame, and wraps the returned 48 kHz PCM as WAV
- incomplete or malformed provider responses fail instead of producing a truncated file
- 60db currently supports WAV playback/output only; its live synthesis response is buffered rather than streamed

Shared speak flags that work on ElevenLabs and 60db include `--voice`, `--speed` / `--rate`, `--stability`, `--similarity`, `--play`, `--output`, `--timeout`, and `--metrics`. On 60db, `--format` accepts only `wav`, and an explicit `--stream` is rejected.

These ElevenLabs speak flags fail fast on 60db: `--model-id`, `--style`, `--speaker-boost` / `--no-speaker-boost`, `--seed`, `--normalize`, `--lang`, and `--latency-tier`. `--stability` / `--similarity` still use the CLI's `0..1` range and are scaled to 60db's documented `0..100` API values. See [docs/providers.md](docs/providers.md) for provider-specific details.

### OpenAI voices

```sh
# With OPENAI_API_KEY set:
sag --provider openai -v marin "Hello world"
sag --provider openai -o hello.wav "Save a voice note"
sag voices --provider openai
```

OpenAI uses the Realtime API with `gpt-realtime-2.1-mini` by default; override it
with `--model-id`. Normal-speed requests start without a session-configuration round trip.
Playback streams PCM through Oto by default. Use `--no-stream` or `--player afplay`
for buffered playback; explicit `--stream --player afplay` is rejected.
Files are 24 kHz mono WAV and are saved only after successful completion.
Non-WAV formats and ElevenLabs voice-tuning flags are rejected.
`--speed` / `--rate` support 0.5–1.5× speed. Built-in voice listing is local;
preview URLs are not available. Realtime is generative: sag requests verbatim
narration, but the model can change wording. After generation, sag compares the
returned transcript with the input and warns about differences or missing transcripts
without printing either text. This ignores case and punctuation; number expansions
and homophones can still produce warnings. Streaming may play changed words before
the warning arrives. Tell listeners the voice is AI-generated.
See [providers](docs/providers.md) for details.

### Deepgram Aura voices

```sh
# With DEEPGRAM_API_KEY set:
sag --provider deepgram "Hello from Thalia"
sag --provider deepgram -v aura-2-apollo-en "Hello from Apollo"
sag voices --provider deepgram --search thalia
sag --provider deepgram -o hello.wav "Save a voice note"
```

Deepgram is always selected explicitly, so its key does not change existing
commands. Aura audio streams as 24 kHz mono PCM through Oto; saved files are
validated WAV. Thalia is the default voice. See [providers](docs/providers.md)
for the supported flags and live voice catalog.

### ChatGPT account voices (experimental)

Use ChatGPT voices such as Maple through Codex's native voice transport:

```sh
sag login --provider chatgpt --device-auth
sag --provider chatgpt -v maple "Hello world"
sag --provider chatgpt -v maple -o hello.wav "Save a voice note"
sag voices --provider chatgpt
```

Requires Codex CLI 0.169.0 or a compatible release and a ChatGPT account with
voice access. This experimental transport is separate from the public OpenAI
Realtime API. Authentication lives in `~/.config/sag/chatgpt`; sag never imports
or replaces your normal Codex login. Existing provider selection stays unchanged.

Playback streams through Oto as audio arrives; output is 24 kHz mono WAV. Use
`--no-stream` or `--player afplay` for buffered playback. Streaming uses a 250 ms
player prebuffer; a fresh account connection still adds startup latency.
On Unix, add `--keep-alive 1m` to keep one fresh voice session ready for the next
request. The first call still connects; subsequent calls can start sooner. Each
session narrates only once, so previous requests cannot alter the next script.
The local worker closes after the idle timeout (maximum 5 minutes). This is off
by default, and idle connections can count toward account voice usage.

`--metrics` includes time to the first PCM chunk during streaming. Requests are limited to
3,500 UTF-8 bytes. Model, speed, and voice-tuning
flags are unsupported. The default timeout is 90 seconds. As with other generative
voices, review narration for wording changes and disclose that it is AI-generated.
See [providers](docs/providers.md#chatgpt-account-experimental) for configuration.

## Usage

Features:
- macOS `say`-style default: `sag "Hello"` routes to `speak` automatically.
- Streaming playback to speakers with optional file output. Playback failures promptly stop the upstream stream and return an error.
- Voice discovery via `sag voices` and `-v ?`.
- Speed/rate controls, latency tiers, and format inference from output extension.
- Model selection via `--model-id` (defaults to `eleven_v3`; use `eleven_multilingual_v2` for a stable baseline).

Speak with ElevenLabs streaming:
```bash
sag speak -v Roger "Hello world"
```

Call it like macOS `say`: omitting the subcommand pipes text to `speak` by default.
```bash
sag "Hello world"
```

macOS `say` compatibility shortcuts (subcommand optional):
```bash
sag -v Roger -r 200 "Faster speech"
sag -o out.mp3 "Save to file"
sag -v ?      # list voices
```

More examples:
```bash
echo "piped input" | sag speak -v Roger
sag speak -v Roger --stream --latency-tier 3 "Faster start"
sag speak -v Roger --speed 1.2 "Talk a bit faster"
sag speak -v Roger --model-id eleven_multilingual_v2 "Use stable v2 baseline"
sag speak -v Roger --output out.wav --format pcm_44100 "Wave output"
SIXTYDB_API_KEY=... sag speak -v Aria --output out.wav --no-play "60db WAV output"
```

Key flags (subset):
- `-v, --voice` voice name or ID (`?` to list)
- `--api-key-file` read API key from a file
- `-r, --rate` words per minute (maps to ElevenLabs speed; default 175)
- `-f, --input-file` read text from file (`-` for stdin)
- `-o, --output` write audio file; format inferred by extension (`.wav` -> PCM, `.mp3` -> MP3)
- `--speed` explicit speed multiplier (0.5–2.0)
- `--stability` v3: `0|0.5|1` (Creative/Natural/Robust); v2/v2.5: 0..1 (higher = more consistent, less expressive)
- `--similarity` / `--similarity-boost` 0..1 (higher = closer to the reference voice)
- `--style` 0..1 (higher = more stylized delivery; model/voice dependent)
- `--speaker-boost` / `--no-speaker-boost` toggle clarity boost (model dependent)
- `--seed` 0..4294967295 best-effort repeatability across runs
- `--normalize` `auto|on|off` numbers/units/URLs normalization (when set)
- `--lang` `en|de|fr|...` 2-letter ISO 639-1 language code (when set)
- `--stream/--no-stream` stream while generating (default on)
- `--latency-tier` 0–4 lower latency tiers
- `--play/--no-play` control speaker playback
- `--player auto|afplay|oto` choose playback backend (`auto` uses Oto for streamed MP3/PCM; other playback uses `afplay` on macOS and Oto elsewhere; also configurable via `SAG_PLAYER`)
- `--timeout` maximum TTS generation time, e.g. `--timeout 5m`; `0` means no internal timeout (default, also configurable via `SAG_TIMEOUT`)
- `--metrics` print basic stats to stderr

Voices:
```bash
sag voices --search english --limit 20
sag voices --search english --limit 5 --try
sag voices --query "crazy scientist" --limit 5 --try
sag voices --label accent=british --label use_case=character --limit 10
```

## Prompting (make it sound better)
Run:
```bash
sag prompting
```

Highlights:
- v2/v2.5: SSML pauses via `<break time="1.5s" />` (v3 does not support SSML breaks).
- v3: use audio tags like `[whispers]` and pause tags like `[short pause]`.
- Use the voice knobs: `--stability`, `--similarity`, `--style`, `--speaker-boost`, plus request controls `--seed`, `--normalize`, `--lang`.

## Models / engines

`sag` supports any ElevenLabs `model_id` via `--model-id` (we pass it through). Practical defaults + common IDs:

| Engine | `--model-id` | Prompting style | Best for |
|---|---|---|---|
| v3 (alpha) | `eleven_v3` (default) | Audio tags like `[whispers]`, `[short pause]` (no SSML `<break>`) | Most expressive / “acting” |
| v2 (stable) | `eleven_multilingual_v2` | SSML `<break>` supported | Reliable baseline, simple prompts |
| v2.5 Flash | `eleven_flash_v2_5` | SSML `<break>` supported | Ultra-low latency (~75ms) + 50% lower price per character |
| v2.5 Turbo | `eleven_turbo_v2_5` | SSML `<break>` supported | Low latency (~250–300ms) + 50% lower price per character |

Notes:
- SSML `<break>` works on v2/v2.5, not v3. Use pause tags on v3 instead.
- Input limits differ by engine (v3: 5,000 chars; v2: 10,000 chars; v2.5 Turbo/Flash: 40,000 chars). If you hit limits, chunk text and stitch audio.
- `--normalize on` may not be available for v2.5 Turbo/Flash (higher latency); prefer `auto`/`off` if it errors.
- Source of truth: ElevenLabs “Models” docs.

## Timeout considerations

Longer text can take more than a minute to generate, especially with `eleven_v3`. By default, `sag` does not add its own generation timeout, so callers such as agents, scripts, shells, or CI jobs can choose the right outer timeout without getting a valid-but-truncated audio file from an internal SIGTERM.

If you want `sag` itself to stop a request, set an explicit duration:
```bash
sag --timeout 5m --no-play -o long.mp3 "Long text..."
SAG_TIMEOUT=5m sag --no-play -o long.mp3 "Long text..."
```

For long agent/script runs, give the outer process timeout enough headroom and verify generated audio duration when truncation would matter:
```bash
ffprobe -v quiet -show_entries format=duration -of csv=p=0 long.mp3
```

## Development
- With pnpm:
  - `pnpm format`
  - `pnpm lint`
  - `pnpm test`
  - `pnpm build`
  - `pnpm sag -- --help` (passes args to the Go binary)
- Direct Go:
  - Format: `go fmt ./...`
  - Lint: `golangci-lint run`
  - Tests: `go test ./...`
  - Build: `go build ./cmd/sag`

## Limitations
- API-key providers require their own key, ChatGPT requires a separate account login, and local mode requires a separately running loopback runtime.
- Voice defaults to first available if not provided.
- Non-mac platforms: playback still works via MP3/WAV decoding + `oto`, but device selection flags are no-ops.
