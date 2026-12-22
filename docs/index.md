---
title: Overview
description: "Read text aloud or save it as audio, like macOS say. Use voices from ElevenLabs or 60db, or an offline voice on your own machine."
permalink: /
---

## Start here

[Install sag](install.md) and [configure one provider](configuration.md). A bare text argument goes to `speak`. With no text arguments, pipe input or pass `-f`. Without `-o`, audio plays through the default device.

```sh
sag voices --limit 5
sag -o hello.mp3 "Hello."
```

## Pick the right command

- [Speak](speak.md) covers text sources, flags, stitching, pronunciation and effects.
- [Voices](voices.md) covers search, filters, library pages and previews.
- [Models](models.md) lists speech limits and supported settings.
- [Streaming](streaming.md) explains HTTP, WebSockets, timestamps and playback.
- [Formats](formats.md) covers file types and sample rates.
- [Providers](providers.md) describes hosted and local boundaries.
- [Automation](agents.md) covers noninteractive jobs and live tests.
