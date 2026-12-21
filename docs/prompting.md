# Prompting

Run `sag prompting` for an offline guide. First choose a voice that already sounds close to the delivery you want. Then adjust the text, changing one setting at a time.

- With v3 try `[whispers] Stay close.` or a `[short pause]` tag. Stability 0 is more variable and 1 more consistent.
- With v4 use punctuation or audio tags. For pronunciation, v4 can interpret IPA between slashes. Omit speed, style, speaker boost and SSML.
- With Multilingual v2 try `<break time="0.5s" />` for pauses. Let the model detect the language.
- For repeated names, supply a pronunciation dictionary. For serial numbers, try writing out digits. Keep dictionary phrases together in one WebSocket input line.

See [ElevenLabs best practices](https://elevenlabs.io/docs/overview/capabilities/text-to-speech/best-practices), [models](models.md) and [speech controls](speak.md).
