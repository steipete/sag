# Quickstart

With `ELEVENLABS_API_KEY` set by a secret manager, run the commands below in a new directory. The first command lists workspace voices. The examples use your configured voice or the first available one. Set `ELEVENLABS_VOICE_ID` to select a specific ID from the list.

```sh
sag voices --limit 3
sag -o hello.mp3 "Hello."
sag --model-id eleven_v4 --timestamps take.jsonl -o take.mp3 "Stay close."
```

`-o` saves without playing. Omit it to hear the result, or add `--play` to save and listen. Timing files must be new. If the key only allows synthesis, use `--voice-id` with a known ID to avoid listing voices.

For a stream of incoming lines, use [WebSocket input](streaming.md). For 60db or Kokoro, start with [providers](providers.md).
