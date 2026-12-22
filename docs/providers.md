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

sag sends text to a separately managed [Kokoro-FastAPI](https://github.com/remsky/Kokoro-FastAPI) server. The client accepts literal loopback HTTP(S) addresses only. It rejects hostnames including `localhost`, credentials, query strings, fragments and redirects. It disables proxies, skips hosted credentials and never switches to a hosted provider on failure.

**The server sees your text.** sag cannot guarantee what another process logs, stores or sends. This release of Kokoro-FastAPI logs parts of the input at its default log level. The commands below reduce logging and restrict networking for both processes. Review the server and its logs before using sensitive text.

### One-time setup with internet access

Tested English speech on macOS 27.3, Apple Silicon CPU, with Python 3.12.16, uv 0.14.0, PyTorch 2.8.0, Kokoro-FastAPI v0.10.0 and Kokoro-82M v1.0. The checkout, Python environment, bytecode and model used about 1.3 GiB. The uv cache accounted for roughly another 830 MiB before any filesystem sharing. Allow 3 GiB of free space plus room for recordings.

Start in a new directory with Git, Python 3.12, uv, curl and shasum available. The tag includes the voice packs. Install the locked dependencies, including the English spaCy model and bundled eSpeak NG library. Skip the Japanese and Chinese source packages. The second pass builds docopt with the locked setuptools from the first pass.

```sh
git clone --depth 1 --branch v0.10.0 https://github.com/remsky/Kokoro-FastAPI.git
cd Kokoro-FastAPI
git rev-parse HEAD
# f2a5270d2ccd9590bc87e2393c774814f23fe7a1

sync_english() {
  uv sync --frozen --python 3.12 --no-dev --no-install-project \
    --no-install-package pyopenjtalk --no-install-package unidic \
    --no-install-package jieba "$@"
}
sync_english --no-build --no-install-package docopt &&
  sync_english --no-build-isolation
```

Fetch just the [pinned weights and configuration](https://huggingface.co/hexgrad/Kokoro-82M/tree/41e5892b9d8b43e56fc560f892312a328a410973). The upstream startup scripts also try to download an optional voice tuner. Skip those scripts. Stop if either checksum fails.

```sh
(
  set -e
  base=https://huggingface.co/hexgrad/Kokoro-82M/resolve/41e5892b9d8b43e56fc560f892312a328a410973
  mkdir -p model/v1_0
  cd model/v1_0
  curl -fL "$base/config.json" -o config.json
  curl -fL "$base/kokoro-v1_0.pth" -o kokoro-v1_0.pth
  shasum -a 256 -c <<'SUMS'
5abb01e2403b072bf03d04fde160443e209d7a0dad49a423be15196b9b43c17f  config.json
496dba118d1a58f5f3db2efc88dbdc216e0483fc89fe6e47ee1f2c53f18ad1e4  kokoro-v1_0.pth
SUMS
)
```

### Start offline on macOS

From the server checkout, save this per-process profile once. It allows TCP on loopback port 8880 and leaves the system firewall unchanged. It restricts network sockets only. `sandbox-exec` is deprecated and may be unavailable on other macOS versions.

```sh
cat > loopback.sb <<'PROFILE'
(version 1)
(allow default)
(deny network*)
(allow network-bind network-inbound (local tcp "localhost:8880"))
(allow network-outbound (remote tcp "localhost:8880"))
PROFILE
sandbox-exec -f loopback.sb curl -q -I --noproxy '*' --max-time 5 http://192.0.2.1/
```

Expect an immediate connection denial. Start the server from the same directory each time and wait for Uvicorn to report that it is listening. Stop with Ctrl-C.

```sh
HF_HUB_OFFLINE=1 HF_HUB_DISABLE_TELEMETRY=1 USE_GPU=false \
  ENABLE_INNO_TUNER=false ENABLE_WEB_PLAYER=false API_LOG_LEVEL=WARNING \
  MODEL_DIR="$PWD/model" VOICES_DIR=src/voices/v1_0 \
  sandbox-exec -f loopback.sb .venv/bin/python -m uvicorn api.src.main:app \
    --host 127.0.0.1 --port 8880
```

In a second terminal in the server checkout, use the same profile for sag. The last command plays through the default audio device.

```sh
sandbox-exec -f loopback.sb sag voices --provider local
sandbox-exec -f loopback.sb sag --provider local --voice-id af_heart \
  --speed 1.2 -o local.mp3 "The red bicycle is waiting by the garden gate."
printf 'Hello locally.\n' | sandbox-exec -f loopback.sb sag --provider local -v heart
```

### Behavior and limits

The default base URL is `http://127.0.0.1:8880/v1`. Keep `/v1` when changing `--base-url` and adjust the profile if you change ports. sag calls `/audio/voices` and `/audio/speech` with model `kokoro` unless you override `--model-id`. Without a voice, sag uses the listed `default_voice` (here `af_heart`) or the first entry if unavailable. Use `--voice-id` for an exact ID or `-v` for a name. The catalog includes languages outside this English setup.

Use `.mp3` or `--format mp3` and speed 0.5–2.0. The server selected 24 kHz mono MP3 in this test. Hosted tuning, sample-rate and bitrate selection, other formats and `voices --try` are unavailable. Standard input is read in full. The tested server defaults to a million characters and a 32 MiB request body limit.

With streaming (the default), sag stages MP3 files beside the destination so an interrupted transfer leaves an existing recording intact. A symlink must point to an existing file. Existing recordings must be readable and writable. Allow space for the temporary recording and a backup. Pipes and devices receive data directly and can receive partial audio. With `--no-stream`, sag requests a complete response and buffers up to 64 MiB of audio.
