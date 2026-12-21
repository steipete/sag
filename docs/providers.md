# Providers

| Provider | Selection | Speech and playback |
| --- | --- | --- |
| ElevenLabs | Only ElevenLabs credentials configured | [HTTP or WebSocket](streaming.md), [multiple formats](formats.md), [voice catalog](voices.md), timing, models, dictionaries, effects and quota |
| 60db | Only 60db credentials configured | Buffered mono WAV, 48 kHz |
| Local | Explicit `--provider local` | Separately managed Kokoro-FastAPI, MP3 |

All three accept voice IDs, text arguments, stdin, input files, speed or rate, playback, file output, timeout and metrics. See [configuration](configuration.md).

## 60db

`GET /default-voices` and `GET /myvoices` form one catalog. When necessary `GET /voices/{id}` supplies details and preview audio. Metadata for filters and previews can be cached for 24 hours under the OS user cache at `sag/voices.json`.

`POST /tts-synthesize` returns NDJSON audio. sag validates frames, decodes chunks and wraps raw PCM as WAV. Use `-o speech.wav`. Explicit streaming and non-WAV output are rejected. Speed accepts 0.5–2.0. Stability and similarity use 0–1 and map to 0–100. Omit model selection, style, speaker boost, seed, normalization, language, latency and ElevenLabs-specific options.

## Local Kokoro

Install [Kokoro-FastAPI](https://github.com/remsky/Kokoro-FastAPI) and its model separately. Bind a trusted runtime to loopback. Use the runtime's own setup instructions for acceleration, licensing and offline operation.

```sh
sag voices --provider local
sag --provider local --voice-id af_heart -o local.mp3 "Hello locally."
```

The default base URL is `http://127.0.0.1:8880/v1`. The client calls `/audio/voices` and `/audio/speech` with the default model `kokoro`. Override it with `--model-id`. Use MP3, streaming or buffered, and speed 0.5–2.0. Use `speak` to preview a voice. Hosted tuning and `voices --try` are unavailable.

The client accepts literal loopback HTTP(S) addresses only. It rejects hostnames including `localhost`, credentials, query strings, fragments and redirects. It disables proxies, skips hosted credentials and has no hosted fallback. sag cannot enforce offline operation of another process. [Issue #46](https://github.com/steipete/sag/issues/46) tracks platform-specific offline verification.
