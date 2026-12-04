# go-elevenlabs

Go client for parts of the [ElevenLabs API](https://elevenlabs.io/docs/api-reference/introduction): text to speech, voices,
voice design and Studio. It only needs the standard library.

This is not an official ElevenLabs library, and ElevenLabs does not endorse it.

## Install

Needs Go 1.27.4 or later, whose predecessors have known vulnerabilities in `net/http` and TLS.

```shell
go get github.com/fd1x/go-elevenlabs
```

## Usage

```go
key, err := elevenlabs.ParseKey(os.Getenv("ELEVENLABS_API_KEY"))
if err != nil {
    return err
}
client := elevenlabs.New(elevenlabs.BaseURL, 2*time.Minute)
speech, err := client.Generate(ctx, key, elevenlabs.Request{
    VoiceID: "a voice's ID", ModelID: "eleven_multilingual_v2", Text: "Good morning!",
})
if err != nil {
    return err
}
return os.WriteFile("morning.mp3", speech.Audio, 0o600)
```

The [package documentation](https://pkg.go.dev/github.com/fd1x/go-elevenlabs) has every call and type.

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

### Keys

A `Key` prints, logs and encodes as `[redacted]`; `Sanitized` gives `sk_1...Zq9x` for showing. It is passed to each call, and
the client neither keeps it nor reads it from the environment.

### Errors

Compare with `errors.Is`, and with `errors.As` for `*StatusError`, a refusal that has no error of its own.

| Call | Errors |
| --- | --- |
| Any, unless it has its own below | `ErrKey`, `ErrTimeout`, `ErrUnreachable`, `*StatusError` |
| `ParseKey` | `ErrKeyShape` |
| `Generate` | `ErrAudio` |
| `Sample` | `ErrAudio`, `ErrNoSample`, `ErrSampleTimeout` |
| `SaveVoice` | `ErrVoiceTimeout` |
| `SetVoiceLabel` | `ErrLabel`, `ErrDescription`, `ErrChangeTimeout` |
| `SetVoiceSettings` | `ErrSettings`, `ErrChangeTimeout` |
| `DeleteVoice` | `ErrChangeTimeout` |
| Studio | `ErrStudio`, also in place of `ErrKey`; `ErrStudioTimeout` where it may have changed something |

A timeout with a name of its own means that the change may have gone through, except for `ErrSampleTimeout`. Arguments that cannot be
valid are refused before anything is sent.
**A generation is retried once**, after five seconds, when ElevenLabs could not be reached, did not answer in time or failed on its side (5xx).
A refusal, 429 included, is never retried, and neither is an answer that arrived but was cut short, because ElevenLabs had already made that generation. Either try may have been charged.

## Testing

`elevenlabstest.Fake` is an `http.Handler` that answers like ElevenLabs and spends nothing:

```go
server := httptest.NewServer(&elevenlabstest.Fake{})
defer server.Close()
client := elevenlabs.New(server.URL, time.Minute)
```

## Stability

Versions follow [semantic versioning](https://semver.org). Before `v1.0.0`, a minor version may change the API. Some calls have only met
the fake; [AGENTS.md](AGENTS.md#known-problems) lists them.

## Contributing

See the [contributing guidelines](https://github.com/fd1x/.github/blob/main/CONTRIBUTING.md). Report a vulnerability as
[SECURITY.md](SECURITY.md) says. `task test` needs no API key and never calls ElevenLabs.

## License

Apache 2.0 — see [LICENSE](LICENSE). ElevenLabs is a trademark of its owner.

## Notes

**A retried generation can be charged twice.** When the first try times out or fails on ElevenLabs' side, it may still have
been made and billed, and the retry is billed again. This is accepted: one retry after a transient failure is worth more than the
rare duplicate charge. A caller that can't afford it passes a context that ends before the five-second pause, so the retry is
never sent.
