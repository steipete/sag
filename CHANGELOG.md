# Changelog

## 0.5.1 - Unreleased

### Added
- Deepgram Aura voice support with explicit provider selection, a live voice catalog, streaming PCM playback, and validated WAV output using a dedicated API key.
- Experimental ChatGPT account voice support, including Maple, via `--provider chatgpt` and a separate `sag login` flow that preserves existing Codex credentials and provider defaults.
- OpenAI Realtime voice support with `OPENAI_API_KEY` / `OPENAI_API_KEY_FILE`, built-in voice selection, and validated WAV playback/output using `gpt-realtime-2.1-mini` by default.
- Explicit `--provider` selection for environments with multiple provider credentials; ambient OpenAI keys preserve existing ElevenLabs/60db commands.
- Start ChatGPT voice playback as PCM arrives instead of waiting for the full narration, while preserving validated WAV saves and buffered playback options.
- Stream OpenAI PCM playback through Oto while retaining validated WAV saves and buffered `afplay` playback.
- Warn when OpenAI narration transcripts differ from the input or are unavailable, with guidance to review the audio before sharing or relying on it, without exposing either text.

### Fixed

- Build and test with Go 1.27.5 for patched HTTP and JSON standard-library vulnerabilities while retaining the Go 1.25 source minimum.
- Use the current ChatGPT, Deepgram, and OpenAI voice catalog directly for queries, label filters, and previews. This avoids a catalog lookup for every voice.
- Recognize short voice IDs such as Deepgram's `aura-2-luna-en` when passed to `--voice`.
- Start ElevenLabs streamed MP3 playback through Oto by default instead of waiting for the full file on macOS; preserve explicit player selection and reduce MP3 prebuffering to 250 ms.
- Update `golang.org/x/net` to fix GO-2026-6859 and GO-2026-5942, including the WebRTC DNS path.
- Add opt-in ChatGPT `--keep-alive` on Unix: prepare a fresh session during playback, reuse the in-memory voice catalog, and send narration over the active WebRTC channel to reduce repeat-request startup delay without reusing conversation history.
- Reduce streaming PCM player startup buffering from 500 ms to 250 ms while retaining enough audio for macOS render blocks and delivery jitter; start the ChatGPT WebRTC audio clock before the data channel opens.
- Avoid a blocked writer when buffered playback fails, honor cancellation while waiting for Oto startup, and report Oto playback errors.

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
