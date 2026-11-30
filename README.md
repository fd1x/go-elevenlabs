# go-elevenlabs

Go client for the parts of the [ElevenLabs API](https://elevenlabs.io/docs/api-reference/introduction) that
[`soundoff`](https://github.com/fd1x/soundoff) uses. It only needs the standard library.

| Call | Key permission |
| --- | --- |
| `Generate` | `text_to_speech` |
| `Voices` | `voices_read` |
| `Subscription` | `user_read` (matched by name, not confirmed) |
| `Models` | `models_read` |
| `DesignVoice` | `voice_generation` (matched by name, not confirmed) |
| `SaveVoice`, `SetVoiceSettings`, `SetVoiceLabel`, `DeleteVoice` | `voices_write` (matched by name, not confirmed); setting also reads, so `voices_read` too |
| `Sample` | `voices_read`; the sample itself is fetched without the key |
| `StudioProjects`, `Chapters`, `Chapter` | `projects_read`, and Studio API access, which ElevenLabs opens on request |
| `CreateStudioProject`, `CreateChapter`, `UpdateChapter` | `projects_write`, and Studio API access |

## Usage

```go
key, err := elevenlabs.ParseKey(os.Getenv("ELEVENLABS_API_KEY"))
if err != nil {
    return err
}
client := elevenlabs.New("https://api.elevenlabs.io", 2*time.Minute)
speech, err := client.Generate(ctx, key, elevenlabs.Request{
    VoiceID: voice, ModelID: "eleven_multilingual_v2", Text: "Good morning!",
})
```

A `Key` prints, logs and encodes as `[redacted]`; `Sanitized` gives `sk_1...Zq9x` for showing.

## Testing

`elevenlabstest.Fake` is an `http.Handler` that answers like ElevenLabs and spends nothing.

## License

Apache 2.0 — see [LICENSE](LICENSE).
