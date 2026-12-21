# Architecture and tests

`cmd/sag/main.go` invokes the Cobra commands in `cmd`. The root inserts `speak` for ordinary text and piped stdin. `cmd/provider.go` selects one provider before voice lookup. The shared voice catalog exposes list, search and details.

## Audio path

- `internal/elevenlabs` owns v2 workspace pagination, models, subscription, dictionaries, effects, HTTP speech, character alignment and the single-voice input WebSocket. It reads the selected voice settings and text from the command. WebSocket input and audio run concurrently.
- `internal/sixtydb` merges the default and account catalogs. It validates the full synthesis response and wraps PCM before playback.
- `internal/localtts` confines Kokoro requests to loopback and bypasses hosted credentials.
- `cmd/speak.go` copies the stream to a file and an optional playback pipe. Early player exit closes both the pipe reader and upstream response. Complete conversions use a byte reader. `internal/audio` provides macOS afplay and cross-platform oto playback.

## Tests

```sh
pnpm check
pnpm build
pnpm docs:build
go test -race -shuffle=on ./cmd ./internal/elevenlabs
```

Synthetic HTTP and WebSocket servers exercise request payloads, pagination, retries, redaction, cancellation, timing and provider boundaries. The docs generator checks links. No key is needed for these tests.

The paid suite requires `ELEVENLABS_API_KEY` plus explicit opt-in, a workspace voice selected with `ELEVENLABS_VOICE_ID` or an available premade voice and permission to read the [catalogs](models.md), subscription and dictionaries. It sends short phrases to the production service using HTTP and WebSocket, checks audio and timing, and uses an existing dictionary if available. It skips provisioning voices or dictionaries. Enterprise retention and professional clone controls are covered with fixtures.

```sh
SAG_LIVE=1 go test -count=1 -run '^TestLive$' -v ./internal/elevenlabs
```
