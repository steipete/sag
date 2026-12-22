# Voices

`sag voices` prints a table with ID, name and category. The default limit is 100. Use `--limit 0` to list all workspace voices. For speech, `-v` accepts a name or ID. A name matches case-insensitively, first exactly and then by substring. `--voice-id` skips lookup. `sag -v '?'` lists the catalog without generating audio.

Set `ELEVENLABS_VOICE_ID` to one of your listed voice IDs before running the details example. [Default voices expire on December 31, 2026](https://elevenlabs.io/docs/help-center/product/voices/my-voices/what-are-default-voices). Review old IDs and select a replacement voice instead of relying on a legacy name.

```sh
sag voices --search warm --limit 3
sag voices --query warm --label gender=male --limit 5
sag voices --details "$ELEVENLABS_VOICE_ID"
sag voices --library --search narrator --limit 3
```

ElevenLabs list and search use the paginated [v2 workspace catalog](https://elevenlabs.io/docs/api-reference/voices/search). `--search` uses the service's search. `--query` ranks keyword matches across names, descriptions, categories and labels. Repeat `--label key=value` to require every filter, ignoring case. Workspace ranking and filters run before the display limit.

For 60db, `--search` matches names in both catalogs. sag checks labels and ranks query matches across those results before applying `--limit`. Voice details are cached for 24 hours. The catalog and detail requests share a 30-second deadline. If detail requests time out, sag uses the available metadata. `--try` checks missing preview URLs during that lookup and skips unavailable previews.

`--details ID` prints the workspace ID, name, category, description, labels and preview URL as JSON. `--library` browses the shared [Voice Library](https://elevenlabs.io/docs/api-reference/voices/voice-library/get-shared) one page at a time. Use `--page` starting at zero and `--limit` from 1 to 100. Local filters apply within the selected page. Browsing does not add voices. Generating speech with a library ID may add it to your workspace.

`--try` plays available preview URLs. Provide a search, query, label or explicit positive limit. Failures are logged and the command fails if no preview plays. Previews use the platform default player. Local Kokoro has no previews. See [providers](providers.md).
