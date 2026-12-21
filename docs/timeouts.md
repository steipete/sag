# Timeouts and long generations

`--timeout` accepts Go durations such as `45s` and `2m30s`. It takes precedence over `SAG_TIMEOUT`. Zero, the default, imposes no generation deadline. Negative values fail. Voice lookup has its own 30-second deadline. The generation context also covers playback. WebSocket sessions have a separate [idle timeout](streaming.md).

Allow time for synthesis, transfer and playback in the parent process. A terminated command can leave an incomplete audio or timing file. Check the exit code, then inspect duration with [ffprobe](formats.md).

Use `sag models` for current character limits. For larger inputs split at sentence boundaries. Use [neighboring text or request IDs](speak.md) for continuity where supported. Keep individual output files until you have verified each segment.
