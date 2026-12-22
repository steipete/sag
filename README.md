<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/readme-banner-dark.png">
  <img src="docs/assets/readme-banner-light.png" alt="sag: give your terminal a voice. The command sag with a sentence, and the sound wave of that sentence.">
</picture>

**sag** reads text aloud or saves it as audio. `sag "Hello"` works like macOS `say`, with voices from ElevenLabs or 60db, or offline with Kokoro running on your own machine.

[Install](#install) · [Speak and save](#speak-and-save) · [Voices and models](#elevenlabs) · [Offline speech](#offline-speech-with-kokoro) · [Changelog](CHANGELOG.md)

## Install

```sh
brew install steipete/tap/sag
```

There are also [downloads](https://github.com/steipete/sag/releases/latest) for macOS, Linux and Windows. To build from source, use Go 1.25 or newer and the [platform prerequisites](docs/install.md). This README describes main; `sag --version` and `sag speak --help` show what your copy supports.

## Speak and save

Set `ELEVENLABS_API_KEY` through your secret manager. For a key file, set `ELEVENLABS_API_KEY_FILE` instead. With one hosted provider configured, `sag` uses it automatically. Set `--provider local` explicitly for Kokoro. See [configuration](docs/configuration.md) for precedence and aliases.

```sh
sag voices --limit 3
sag -o hello.mp3 "Hello."
printf 'Kumusta.\n' | sag --model-id eleven_v4 --lang fil -o hello.wav --format wav_24000
printf 'Welcome.\n' | sag -f - -o piped.mp3 --no-stream
```

Omit `-o` for speaker playback. Use `--play` with `-o` to do both. On macOS the default `afplay` waits for a complete file. `--player oto` can start playing MP3 while bytes arrive. Use `--no-play` for file-only formats. A generation deadline is optional. Set `--timeout 2m` or `SAG_TIMEOUT` if you need one.

## ElevenLabs

Set `ELEVENLABS_VOICE_ID` to an ID from `sag voices` for the following examples. [Legacy default voices expire December 31, 2026](https://elevenlabs.io/docs/help-center/product/voices/my-voices/what-are-default-voices). Check saved IDs before that date.

```sh
sag models
sag quota
sag voices --library --search narrator --limit 3
sag voices --details "$ELEVENLABS_VOICE_ID"
sag dictionaries
sag effects
sag prompting
```

`sag models` shows the current speech models, character limits, language codes and support for speed, style and speaker boost. The HTTP default stays `eleven_v3`. It supports stability presets but has no speed or similarity control. Use `eleven_v4` or `eleven_v4_turbo` for longer scripts, `eleven_multilingual_v2` for speed, style and speaker boost, and `eleven_flash_v2_5` for low-latency input streaming. See [models](docs/models.md) and [prompting](docs/prompting.md).

```sh
sag --model-id eleven_v4 --stability 0.4 --similarity 0.8 --metrics --timestamps take.jsonl -o take.mp3 "Stay close."
printf 'Ready.\nGo.\n' | sag --websocket --flush -o lines.mp3
```

HTTP streams audio by default after reading the full text. `--websocket` sends one line at a time and defaults to Flash v2.5. `--timestamps` saves character timing separately. `--metrics` includes the request ID for stitching when returned. WAV uses full HTTP conversion. Raw PCM supports streaming at all seven rates. [Streaming](docs/streaming.md) covers timing units, socket options and partial files. [Formats](docs/formats.md) lists every encoding and sample rate.

## Other providers

With only `SIXTYDB_API_KEY` or `SIXTYDB_API_KEY_FILE` set, use `sag voices` to pick a voice. 60db returns buffered 48 kHz WAV.

## Offline speech with Kokoro

Follow the [English setup and offline instructions](docs/providers.md#local-kokoro) to download Kokoro-82M v1.0 once and start Kokoro-FastAPI v0.10.0 at `127.0.0.1:8880`. Tested on Apple Silicon with macOS 27.3 and Python 3.12.16. Allow about 1.3 GiB for the server, environment and model, plus space for installation caches. No hosted key is needed.

```sh
sag voices --provider local
sag --provider local --voice-id af_heart -o local.mp3 "Hello locally."
printf 'Hello again.\n' | sag --provider local -v heart --speed 1.2
```

Local output is MP3 only. Omit the voice to use the server's default when listed. sag bypasses hosted credentials and proxies, refuses redirects and connects only to literal loopback addresses. If the server stops, sag fails without switching providers. The separate server receives the text and controls its own logging and network access.

See [providers](docs/providers.md), the [full flag reference](docs/speak.md), [voice selection](docs/voices.md) and [troubleshooting](docs/troubleshooting.md).

## Development

```sh
pnpm check
pnpm build
pnpm docs:build
```

The default tests use local fixtures. To exercise the live ElevenLabs APIs with a workspace voice, provide `ELEVENLABS_API_KEY` in the environment and explicitly enable the paid test.

```sh
SAG_LIVE=1 go test -count=1 -run '^TestLive$' -v ./internal/elevenlabs
```

Set `ELEVENLABS_VOICE_ID` to a suitable workspace voice. If unset, the suite looks for a premade voice and stops if none is available. The suite needs catalog, subscription and speech permissions. It sends short synthetic phrases, reads the first active pronunciation dictionary if present and creates no voice or dictionary. See [architecture and tests](docs/architecture.md).
