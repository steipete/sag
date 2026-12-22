# Configuration

`sag` has no configuration file. It reads flags and environment variables. Use a secret manager to inject a key or point to a protected text file. Command-line keys can appear in shell history and process listings.

| Setting | Resolution order |
| --- | --- |
| Provider | `--provider auto` requires exactly one hosted key. `--provider local` bypasses hosted keys. |
| ElevenLabs key | `--api-key`, `--api-key-file`, `ELEVENLABS_API_KEY_FILE`, `SAG_API_KEY_FILE`, `ELEVENLABS_API_KEY`, `SAG_API_KEY` |
| 60db key | `SIXTYDB_API_KEY`, `SIXTYDB_API_KEY_FILE` |
| ElevenLabs voice | `--voice-id` or `-v`, then `ELEVENLABS_VOICE_ID`, `SAG_VOICE_ID`, first workspace voice |
| Generation timeout | `--timeout`, `SAG_TIMEOUT`, then zero (no deadline) |
| Playback | `--player afplay` or `--player oto`, otherwise `SAG_PLAYER` or platform auto |
| Live tests | `SAG_LIVE=1` and `ELEVENLABS_API_KEY` together enable paid tests |

Key files are trimmed. Missing or empty configured files are errors. The voice environment variables are IDs. With no voice specified, local uses the server's `default_voice` if listed, otherwise the first catalog entry. 60db uses the first catalog entry.

`--base-url` changes the destination for the selected provider. Hosted credentials go there, so choose a trusted origin. Defaults are `https://api.elevenlabs.io`, `https://api.60db.ai` and `http://127.0.0.1:8880/v1`. See [providers](providers.md) for local restrictions. ElevenLabs API redirects are refused.

Put the subcommand before its flags, as in `sag voices --provider local`. An initial flag without a subcommand selects `speak`, except for help. `-V` or `--version` prints the binary version. `-h` and `--help` show help. `prompting`, `prompt`, `guide` and `tips` print the same offline guide.
