# Automation

Set `ELEVENLABS_VOICE_ID` to a workspace ID, use `--voice-id` to skip name lookup, and pass text on stdin to keep it out of command history. Use `-o` to avoid playback and provide a generation deadline appropriate for the text.

```sh
printf 'Ready.\n' | sag --voice-id "$ELEVENLABS_VOICE_ID" --timeout 2m -o ready.mp3 --metrics
```

Check the exit status before publishing the file. For durable results, write to a unique staging path, verify the audio and move the completed file into place. A timeout or failed stream can leave partial data. Timing files contain the text. Metrics go to stderr and can contain voice and request IDs.

Protect API keys with your secret manager. See [configuration](configuration.md) for key-file precedence and [tests](architecture.md) for explicit live opt-in.
