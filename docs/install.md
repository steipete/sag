# Install

Use the [latest release](https://github.com/steipete/sag/releases/latest) for a prebuilt binary. Choose macOS 15 or later, Linux amd64 or arm64, or Windows amd64. Extract the binary onto your PATH. Linux playback requires ALSA. The Homebrew formula is `steipete/tap/sag`. Homebrew may ask you to trust that tap.

## Build from source

Use Go 1.25 or newer. The repository selects a patched build toolchain. Debian and Ubuntu builds need `build-essential`, `pkg-config` and `libasound2-dev`. macOS builds need the command-line developer tools.

```sh
go build -o sag ./cmd/sag
./sag --version
./sag speak --help
```

The build from main may include commands absent from a published binary. See [configuration](configuration.md) for API keys and [providers](providers.md) for the separate local runtime.
