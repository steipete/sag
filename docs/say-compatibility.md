# macOS say compatibility

`sag` accepts text arguments, piped input, `-f` for files, `-v` for voices, `-r` for rate and `-o` for output. Quote `'?'` to avoid shell expansion when listing voices. The rate multiplier is words per minute divided by 175, so actual pace depends on the voice. The default ElevenLabs output is MP3.

The following compatibility flags are accepted and ignored. `--progress` is a switch. `--audio-device`, `--network-send`, `--interactive`, `--file-format` and `--data-format` take strings. `--channels`, `--bit-rate` and `--quality` take integers.

Use [formats](formats.md) to select an encoding and [streaming](streaming.md) to select a player. The operating system selects the output device.
