# go-elevenlabs

> Go client for parts of the [ElevenLabs API](https://elevenlabs.io/docs/api-reference/introduction): text to speech, voices, voice design and Studio. It only needs the standard library.

## Table of Contents

<!-- TOC -->
- [go-elevenlabs](#go-elevenlabs)
  - [Table of Contents](#table-of-contents)
  - [Requirements](#requirements)
    - [Development requirements](#development-requirements)
  - [Usage](#usage)
    - [Install](#install)
    - [Quick start](#quick-start)
    - [Keys](#keys)
    - [Errors](#errors)
    - [Testing](#testing)
    - [Stability](#stability)
  - [Notes](#notes)
    - [Retries](#retries)
    - [Contributing](#contributing)
  - [Author Information](#author-information)
  - [License](#license)
<!-- TOC -->

## Requirements

- Go `v1.27.5` or [newer](https://go.dev/dl/); Go releases before 1.27.4 have known vulnerabilities in `net/http` and TLS.
- An ElevenLabs API key with the permissions each call needs; see [Quick start](#quick-start).

### Development requirements

- Task `v3.55.0` or [newer](https://taskfile.dev/docs/installation).
- Go `v1.27.5` or [newer](https://go.dev/dl/), for `task test`.
- golangci-lint `v2.16.0` or [newer](https://golangci-lint.run/welcome/install/), for `task lint`.
- govulncheck `v1.11.0` or [newer](https://pkg.go.dev/golang.org/x/vuln/cmd/govulncheck), for `task lint`.
- markdownlint-cli `v0.50.1` or [newer](https://github.com/igorshubovych/markdownlint-cli), for `task lint`.
- yamllint `v1.38.0` or [newer](https://github.com/adrienverge/yamllint), for `task lint`.
- shellcheck `v0.12.0` or [newer](https://github.com/koalaman/shellcheck#installing), for `task lint`.
- Vale `v3.32.0` or [newer](https://vale.sh/docs/install), for `task lint`.
- pnpm `v12.30.1` or [newer](https://pnpm.io/installation), which installs the JavaScript and CSS linters pinned in `tooling`, for `task lint`.
- A `tooling` checkout beside this repository, which provides the shared lint tasks.
- Semgrep `v1.189.0` or [newer](https://semgrep.dev/docs/getting-started/quickstart), for `task semgrep`.

## Usage

### Install

```shell
go get github.com/fd1x/go-elevenlabs
```

### Quick start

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

### Testing

`elevenlabstest.Fake` is an `http.Handler` that answers like ElevenLabs and spends nothing:

```go
server := httptest.NewServer(&elevenlabstest.Fake{})
defer server.Close()
client := elevenlabs.New(server.URL, time.Minute)
```

### Stability

Versions follow [semantic versioning](https://semver.org). Before `v1.0.0`, a minor version may change the API. Some calls have only met
the fake; [AGENTS.md](AGENTS.md#known-problems) lists them.

## Notes

This is not an official ElevenLabs library, and ElevenLabs does not endorse it. ElevenLabs is a trademark of its owner.

### Retries

**A retried generation can be charged twice.** When the first try times out or fails on ElevenLabs' side, it may still have
been made and billed, and the retry is billed again. This is accepted: one retry after a transient failure is worth more than the
rare duplicate charge. A caller that can't afford it passes a context that ends before the five-second pause, so the retry is
never sent.

### Contributing

See the [contributing guidelines](https://github.com/fd1x/.github/blob/main/CONTRIBUTING.md). Report a vulnerability as
[SECURITY.md](SECURITY.md) says. `task test` needs no API key and never calls ElevenLabs.

## Author Information

This module is maintained by the contributors listed on [GitHub](https://github.com/fd1x/go-elevenlabs/graphs/contributors).

## License

Licensed under the Apache License, Version 2.0 (the "License").

You may obtain a copy of the License at [apache.org/licenses/LICENSE-2.0](http://www.apache.org/licenses/LICENSE-2.0).

Unless required by applicable law or agreed to in writing, software distributed under the License is distributed on an _"AS IS"_ basis, without WARRANTIES or conditions of any kind, either express or implied.

See the License for the specific language governing permissions and limitations under the License.

<!-- fd1x README format v1.6 -->
