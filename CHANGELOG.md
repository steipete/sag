# Changelog

## 0.7.2 - Unreleased

## 0.7.1 - 2026-12-22

**Highlights:** An empty `--output ""` could play private text aloud instead of saving it. If you left out the file name, sag could overwrite a file named after the next flag. Both problems affected v0.1.0 through v0.7.0, including the first GitHub Release (v0.2.0). Upgrade to v0.7.1 (#68).

### Fixed
- Show help without synthesizing speech and reject blank arguments or missing option values. An empty `--output` could play private text aloud, and `--output --no-play` could overwrite a file named `--no-play`.

### Updating scripts
Omit optional flags and blank text arguments instead of passing empty strings. If you need a recording, check that the path is nonblank before calling sag. Omitting `--output` enables playback by default. Since v0.2.1, a valid output path disables playback unless you also pass `--play`.

`--base-url ""` still selects the provider default. To pass a literal flag as a value, use `=`, as in `--previous-text=--help`.

## 0.7.0 - 2026-12-22

**Highlights:** When a key, voice or connection is missing, sag now prints just the error and skips about 60 lines of help. Unknown flags still show usage (#65). 60db searches no longer crash or miss matches beyond `--limit`, and unavailable previews no longer cause repeated timeouts (#64).

### Fixed
- Show just the error when a key, voice or connection is missing instead of burying it under the full help. Unknown flags still print the usage.
- Prevent crashes when fetching 60db voice details, filter and rank before limiting search results, and avoid repeated requests for unavailable previews.
- Keep the speech model table and documentation navigation within the screen on narrow phones.

ElevenLabs retires its legacy default voices on December 31, 2026. Run `sag voices` to see current IDs.

## 0.6.2 - 2026-12-22

**Highlights:** If you press Ctrl-C or lose the connection, sag now keeps your existing recording intact across all providers, including ElevenLabs HTTP streaming (#61). ElevenLabs retires legacy default voices on 2026-12-31. Check saved IDs with `sag voices` using the catalog updated in 0.6.0 (#55).

### Fixed
- Keep existing recordings intact when ElevenLabs HTTP streams fail or you press Ctrl-C. All providers now discard incomplete audio from staged files. Streaming playback still starts as audio arrives.

### Recording safety
This fixes the limitation described in the 0.6.1 notes. With ordinary ElevenLabs HTTP streaming, sag now saves the recording only after the stream and any playback finish successfully. With `--play -o`, a streaming player such as `oto` can still start before the download finishes.

Pipes and devices can receive partial audio. For regular files, allow space for the new recording and a backup. The [recording safety guide](https://github.com/steipete/sag/blob/v0.6.2/docs/streaming.md#recording-safety) explains how to recover if the final copy fails.

## 0.6.1 - 2026-12-21

**Highlights:** If a local Kokoro stream fails, sag keeps your existing MP3 intact (#58). ElevenLabs retires legacy default voices on 2026-12-31. Check saved IDs with `sag voices` using the updated catalog from 0.6.0 (#55).

### Fixed
- Honor Kokoro's default voice, rank local matches before limiting results, send the selected streaming mode and protect saved MP3s if the server disconnects. Includes a tested offline setup for Apple Silicon. Thanks @peetzweg. (#46)

### Recording safety
PR #58 protects recordings for the local Kokoro workflow requested in #46. With `--provider local`, sag writes streamed MP3s to a temporary file and updates the recording only after the stream succeeds. Pipes and devices receive audio directly and can receive partial output.

ElevenLabs behavior is unchanged. Ordinary HTTP streaming writes directly to the destination and can truncate an existing file if interrupted. ElevenLabs already stages `--websocket` recordings and file-only HTTP conversions with `--timestamps` and either `--no-stream` or WAV output.

### Offline setup
The [English setup guide](https://github.com/steipete/sag/blob/v0.6.1/docs/providers.md#local-kokoro) covers the configuration tested on Apple silicon with Kokoro-FastAPI v0.10.0 and Kokoro-82M v1.0. The Kokoro server can log the text it receives, even offline.

## 0.6.0 - 2026-12-21

**Highlights:** Discover voices and stream text over WebSocket with the current ElevenLabs API (#55). Check saved IDs with `sag voices` before ElevenLabs retires legacy default voices on 2026-12-31. Go 1.27.5 fixes HTTP and JSON security vulnerabilities.

### Added
- Discover current ElevenLabs speech models, limits, languages, shared voices, voice details, pronunciation dictionaries, speech effects and subscription usage.
- Stream input lines over WebSocket, replace the output file only after a successful socket run, save character timing with HTTP or WebSocket audio, and pass neighboring text, request IDs, dictionary versions, retention and professional clone options.
- Show generation IDs, character cost, concurrency and rate-limit metadata when available. Report structured API errors and retry throttled HTTP requests with bounded backoff.

### Changed
- Respect stored ElevenLabs voice settings and current model capabilities, including v4 controls, 0.7–1.2 speed where supported and three-letter language IDs. Reject ineffectual v3 rate, speed and similarity controls before synthesis. Warn and omit unsupported Multilingual v2 language hints. Keep the deprecated `--latency-tier` flag as a no-op.

### Fixed
- Save real WAV files for ElevenLabs `.wav` and `.wave` output, preserve 48 kHz PCM streaming, and reject raw speaker playback and Opus on unsupported players before spending credits.
- Page through the v2 workspace voice catalog, apply filters before limiting results and surface search errors instead of falling back to the legacy list.
- Build and test with Go 1.27.5 for patched HTTP and JSON standard-library vulnerabilities while retaining the Go 1.25 source minimum.

## 0.5.0 - 2026-12-09

**Highlights:** Use a separately managed local Kokoro speech runtime through an explicit loopback-only adapter, and restore baseline Linux amd64 release compatibility.

### Added
- Add an explicit loopback-only adapter for a separately managed Kokoro-FastAPI runtime, with no hosted credentials or automatic fallback. Thanks @peetzweg. (#46)

### Fixed
- Pin release-workflows v1.13.1 to restore baseline Linux amd64 compatibility for split CGO release builds and reject newer CPU requirements before upload.
- Wait for uploaded documentation artifacts to become discoverable before GitHub Pages deployment.
- Declare the fleet's `xcode-27` runner for actionlint so the documented workflow validation accepts the required macOS build runner.

## 0.4.6 - 2026-11-15

**Highlights:** Preserve 60db audio prefixes, accept the full documented speed range, and update the patched Go build toolchain.

### Fixed
- Preserve 60db PCM beginning with a brace or an MP3-like sync prefix, and accept the documented 0.5–2.0 speed endpoints. Thanks @SebTardif.

### Changed
- Update audio dependencies and build with patched Go 1.27.4 while retaining Go 1.25 support.

## 0.4.5 - 2026-10-23

**Highlights:** Streamed playback stops upstream work promptly and preserves player and provider errors.

### Fixed
- Stop upstream reads and pipe writes when streamed playback ends early, return player failures, reject interrupted output saves, and preserve provider read errors. Thanks @SebTardif (#35).

## 0.4.4 - 2026-10-20

### Highlights
- Fix certificate validation vulnerability GO-2026-6809 in release binaries.

### Fixed
- Build with Go 1.27.3 to fix certificate validation vulnerability GO-2026-6809.

### Changed
- Move macOS CI and release verification to macOS 27 runners while retaining the macOS 15 deployment target; add a release dry run that skips publication and Homebrew updates.
- Build and test with Go 1.27.2 to fix reachable standard-library vulnerabilities while retaining the Go 1.25 source minimum.

## 0.4.3 - 2026-09-14

### Highlights
- macOS downloads are signed and notarized.
- Homebrew installs verified native archives on Apple Silicon, Intel, and both Linux architectures.

### Fixed
- Release binaries for macOS are now Developer ID signed and notarized, so direct downloads pass Gatekeeper.
- Homebrew release updates now use verified binary archives and checksums for both macOS and Linux architectures, including Linux ARM.

### Changed
- Release archives retain their architecture-specific names; the universal macOS archive now uses `sag_<version>_universal_darwin_all.tar.gz`, and `SHA256SUMS` replaces the versioned checksum manifest and per-archive checksum files.

## 0.4.2 - 2026-09-13

### Fixed
- macOS release builds now explicitly retain the existing macOS 15 minimum when the build runner or SDK changes.
- Source-install documentation now requires Go 1.25+, matching `go.mod`.

### Changed
- Updated Oto to 3.4.1 and purego to 0.11.0 for upstream platform and FFI fixes; refreshed Go/Node setup and lint tooling while retaining Go 1.25+ support. CI now also verifies the docs build.

## 0.4.1 - 2026-07-01

### Fixed
- Explicit `--format` values now override output-extension inference, preserving the requested ElevenLabs audio format. (#21/#22, thanks @100yenadmin)

## 0.4.0 - 2026-06-11
### Added
- Added live-tested 60db provider support via `/default-voices`, `/myvoices`, and `/tts-synthesize`, including bounded NDJSON decoding, incomplete-response rejection, and PCM-to-WAV playback. (#20, thanks @manishEMS47)
### Changed
- Release archives now include target-specific macOS and Linux assets for Homebrew and aqua installers.

## 0.3.0 - 2026-05-06
### Added
- Voice discovery: semantic `--query` over name/description/labels, repeatable `--label` filters, preview playback via `--try`, metadata caching, and server-side name search when supported.
- Bare `sag` now reads piped stdin like macOS `say`, so `echo "hello" | sag` speaks the text without requiring the `speak` subcommand. (#14, thanks @atdrendel)
### Fixed
- `--format` and `.ogg`/`.opus` output paths now request native ElevenLabs Opus output instead of always receiving MP3. (#16, thanks @derspotter)
- Long TTS generation no longer hits hidden 60s/90s internal timeouts; use `--timeout` or `SAG_TIMEOUT` when you want `sag` to enforce a limit. (#17/#18, thanks @sumurtk2)
- `--no-play` and `--no-stream` are now accepted aliases for `--play=false` and `--stream=false`.
- macOS playback now defaults to `afplay` for better AirPlay routing, with `--player oto` / `SAG_PLAYER=oto` available as a fallback. (#15, thanks @s0up4200)

## 0.2.2 - 2026-01-24
### Fixed
- Voice ID resolution respects `--voice-id` and avoids misclassifying long names; `--rate` now overrides `--speed` validation. (#7, thanks @joelbdavies)
- Voice name matching now uses exact/substring checks without falling back to unrelated voices; voice search is handled client-side. (#8, thanks @joelbdavies)
- `sag help` and `sag completion` no longer default to `speak`. (#4, thanks @GiGurra)
### Added
- `--api-key-file` and `ELEVENLABS_API_KEY_FILE`/`SAG_API_KEY_FILE` support for loading API keys from a file. (#6, thanks @GiGurra)

## 0.2.1 - 2026-01-01
### Fixed
- `-o/--output` now disables speaker playback by default unless `--play` is explicitly set. Previously `-o` saved to file AND played through speakers, which was confusing.

## 0.2.0 - 2025-12-19
### Added
- Voice control flags: `--stability`, `--similarity`/`--similarity-boost`, `--style`, `--speaker-boost`/`--no-speaker-boost`.
- Request controls: `--seed`, `--normalize (auto|on|off)`, `--lang` (ISO 639-1).
- `--metrics` to print basic request stats (chars/bytes/duration) to stderr.
- `sag prompting` command and README section with prompting tips.
### Changed
- Default model is now `eleven_v3` (override with `--model-id eleven_multilingual_v2` for a stable baseline).

## 0.1.1 - 2025-12-19
### Changed
- Release metadata only (patch bump).

## 0.1.0 - 2025-12-08
### Added
- Initial release of `sag` ElevenLabs TTS CLI with macOS `say`-style flags.
- Streaming default playback to speakers with optional file output; cross-platform audio via go-mp3 + oto.
- Voice listing (`sag voices`) and voice resolution by name/ID, including `?` to list.
- macOS `say` compatibility: `-v/--voice`, `-r/--rate`, `-f/--input-file`, `-o/--output`, plus accepted no-op flags.
- Auto-routing bare `sag ...` text/flags to `speak` subcommand, including npm/pnpm `--` pass-through support.
- Speed control (`--speed` or `--rate`), latency tier selection, model/format overrides with extension inference.
- Default voice fallback to first available when none provided; env support `ELEVENLABS_VOICE_ID` or `SAG_VOICE_ID`.
- Config via `ELEVENLABS_API_KEY`/`SAG_API_KEY`; `--api-key` and `--base-url` overrides.
- Tests for format inference, text sourcing, voice resolution helpers, and default `speak` routing behavior.
- Help/README improvements: feature overview, examples for subcommand-less usage, and voice discovery guidance.
- Homebrew tap formula (`brew install steipete/tap/sag`) and release playbook.
- CI workflow (lint + tests) and golangci-lint config.
- Documentation: README, docs/spec.md, and usage examples.
- Version flag (`--version` / `-V`) reporting 0.1.0; help available without API key.
