# ElevenLabs speech models

Use `sag models` for the current catalog. It selects `can_do_text_to_speech` entries from [GET /v1/models](https://elevenlabs.io/docs/api-reference/models/list) and prints the ID, name, `maximum_text_length_per_request`, style and boost support, and language codes. Unreported limits and capabilities appear as `unknown` and do not block synthesis. New model IDs pass through. sag checks the catalog for long HTTP input, explicit language, style or speaker boost. A restricted key can still synthesize without catalog permission. The service enforces final availability and limits.

## Catalog on December 21, 2026

Limits are in characters per request.

| Model | Limit | Notes |
| --- | ---: | --- |
| `eleven_v4` | 100,000 | Expressive speech and long scripts |
| `eleven_v4_turbo` | 100,000 | Lower-latency v4 |
| `eleven_v3` | 5,000 | Default HTTP model. Use audio tags and stability 0, 0.5 or 1. [Speed, similarity and boost are unavailable](https://elevenlabs.io/docs/eleven-creative/playground/text-to-speech). |
| `eleven_v3_conversational` | 5,000 | Conversational delivery, speaker boost |
| `eleven_multilingual_v2` | 10,000 | Style and speaker boost. Omit `--lang`. |
| `eleven_flash_v2_5` | 40,000 | Multilingual. Default WebSocket model. |
| `eleven_flash_v2` | 30,000 | English |
| `eleven_turbo_v2_5` | 40,000 | Deprecated. Prefer Flash v2.5. |
| `eleven_turbo_v2` | 30,000 | Deprecated. Prefer Flash v2. |

Both v4 models support stability and similarity from 0 to 1. Speed, style, speaker boost and SSML are unavailable. Use `--clone-strength` only with a matching professional clone. See [v4 controls](https://elevenlabs.io/docs/overview/capabilities/text-to-speech/eleven-v4) and [model status](https://elevenlabs.io/docs/overview/models).

For usage, `sag quota` prints JSON with `tier`, `status`, `character_count`, `character_limit` and `next_character_count_reset_unix`. The last field can be null. `--metrics` reports `character-cost` when present. Input length and cost can differ. See [speech options](speak.md) for normalization, dictionaries and stitching.
