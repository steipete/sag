# Command reference

`sag` provides single-voice text to speech. The [global configuration](configuration.md) applies to the following commands. Put the command first, then its flags.

| Command | Purpose |
| --- | --- |
| `sag speak` | [Synthesize speech](speak.md). Also the default when given text or piped input. |
| `sag voices` | [Search, inspect and preview voices](voices.md) |
| `sag prompting` | [Offline prompting guide](prompting.md) |
| `sag models` | [ElevenLabs model capabilities](models.md) |
| `sag quota` | Current ElevenLabs subscription usage as JSON |
| `sag dictionaries` | Pronunciation dictionary IDs, latest version IDs and names |
| `sag effects` | ElevenLabs filter presets, environments and backgrounds as JSON |
| `sag help`, `sag completion` | Cobra command help and shell completion scripts |

See [provider support](providers.md), [formats](formats.md), [input streaming](streaming.md) and [macOS compatibility](say-compatibility.md).
