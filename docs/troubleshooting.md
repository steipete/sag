# Troubleshooting

## Missing or ambiguous credentials

Keep exactly one hosted key configured. Check key-file variables as well as direct key variables. Choose `--provider local` to bypass all hosted sources. See [configuration](configuration.md).

## Missing voice or model

Check `sag voices` for workspace voices and `sag models` for available speech models. A library listing alone does not guarantee access. Use `--voice-id` for known IDs if the key cannot read the workspace. Verify the language, model limit and supported controls before synthesizing.

## API errors

401 and 403 can indicate an invalid key, missing permissions, plan restrictions or exhausted quota. Check the returned code and `sag quota`. Validation errors identify the affected parameter when supplied. For 429 errors, reduce request frequency or parallelism. Keep the request ID for support.

HTTP requests retry rate or concurrency rejections up to twice with backoff, respecting Retry-After up to ten seconds. Longer waits return to the caller. Catalog GETs also retry 502, 503 and 504. Ambiguous synthesis failures, interrupted streams and WebSocket sessions are never automatically replayed.

## Playback and files

Use `-o` to isolate generation from playback. Use MP3 or WAV for speakers. Raw PCM lacks a WAV header. Choose `--format wav_24000` if your plan excludes 44.1 kHz WAV. Check the default audio device, the Linux ALSA runtime and [playback settings](streaming.md). An interrupted generation leaves [existing recordings intact](streaming.md#recording-safety). Timing data can be incomplete. Use a new path for each timing file.
