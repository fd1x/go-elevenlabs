# AGENTS.md — go-elevenlabs

A Go client for text to speech, voices, voice design, models and Studio projects at ElevenLabs. It is public: nothing about what uses it, or whose account, belongs here.

## Build & Test

**Always use Taskfile commands; never run bare `go`.** `task test`, `task lint`.

**Never call the real ElevenLabs API from a test**: every generation spends money.

## Conventions

- **Standard library only**, apart from testify in tests.
- **A generation is retried once**, and only when ElevenLabs was not reached, timed out or answered 5xx; a refusal (4xx, including a 429) or an answer that arrived but was cut short (the generation was already made) never is. Either try may have been charged.
- **The key is passed to each call and never read from the environment or kept.** Errors drop any ElevenLabs message that quotes part of it.
- **`elevenlabstest` shares no code with the client**, so the two are checked against each other.
- Redirects are not followed, since `net/http` would forward `xi-api-key`.

## Known problems

- **The Studio calls have only met the fake and a refusal.** Unverified: that a sent `block_id` is kept, and that an update answers with
  the new blocks in order.
- `DesignVoice` with `eleven_ttv_v3` worked for real on 2026-11-29, and `SaveVoice` with a language label on 2026-12-01. Unverified: which
  permissions saving needs, what a design costs, and how long a preview can be saved.
- **`SetVoiceSettings` has only met the fake.** The documentation does not say whether an edit resets what it leaves out, so the settings are
  read, changed, sent back whole and read again (`ErrSettings`). `mp3_44100_192` needs the Creator plan; a design below it is refused, and presumably a generation.
- **Labelling a voice has only met the fake and a refusal**; deleting one, from the library or made by the account, worked for real on 2026-11-30. The documentation names only `language`, `accent`, `gender` and `age` as label keys, so
  `SetVoiceLabel` reads the voice back (`ErrLabel`). An edit refuses a description over 500 characters, which some voices have
  (seen 2026-11-30); it is then left out, and whether ElevenLabs keeps it is unverified (`ErrDescription`). It also says only a voice the account made can be edited.
- ElevenLabs refuses a wrong key and one missing a permission with the same 401; `ErrKey` carries its message. An account without Studio
  API access answers 403 (`ErrStudio`).
- The documentation names no response header of a generation; `history-item-id` and `request-id` were there on 74 of 74 on 2026-12-01, all `mp3_44100_192`.
- The response content type of a generation is undocumented, so `Generate` checks for an MP3's first bytes.
