# sag prompting guide

Start with the voice. Run `sag voices --limit 3` or pick a voice ID. Run `sag models` for supported languages, style, speaker boost and character limits.

- `eleven_v3` is the HTTP default. Try `[whispers] Stay close.` or `[short pause]`. Stability accepts 0, 0.5 or 1. Skip SSML.
- `eleven_v4` and `eleven_v4_turbo` take audio tags and continuous stability and similarity. Shape pacing with punctuation. Omit speed, style, speaker boost and SSML.
- `eleven_multilingual_v2` supports style, speaker boost and pauses such as `<break time="0.5s" />`. Omit --lang.
- `eleven_flash_v2_5` is the default for --websocket. Send complete phrases, one per line. Write out numbers if normalization changes the pronunciation.

Use --dictionary ID:VERSION for recurring terms. Use --previous-text or --next-text for surrounding context. For repeat takes, --seed is best effort. Use --metrics to see request IDs and costs when supplied.

https://elevenlabs.io/docs/overview/capabilities/text-to-speech/best-practices
