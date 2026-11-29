# AGENTS.md — go-elevenlabs

A Go client for text to speech, voices, voice design, models and Studio projects at ElevenLabs. Extracted from `soundoff`, its first consumer.

## Build & Test

**Always use Taskfile commands; never run bare `go`.** `task test`, `task lint`.

**Never call the real ElevenLabs API from a test**: every generation spends money.

## Conventions

- **Standard library only**, apart from testify in tests.
- **A generation is never retried**: one that failed here may still have been charged.
- **The key is passed to each call and never read from the environment or kept.** Errors drop any ElevenLabs message that quotes part of it.
- **`elevenlabstest` shares no code with the client**, so the two are checked against each other.
- Redirects are not followed, since `net/http` would forward `xi-api-key`.

## Known problems

- **The Studio calls have only met the fake and a refusal.** Unverified: that a sent `block_id` is kept, and that an update answers with
  the new blocks in order.
- **Saving a designed voice has only met the fake**; `DesignVoice` with `eleven_ttv_v3` worked for real on 2026-11-29. Unverified: which
  permissions saving needs, what a design costs, and how long a preview can be saved.
- ElevenLabs refuses a wrong key and one missing a permission with the same 401; `ErrKey` carries its message. An account without Studio
  API access answers 403 (`ErrStudio`).
- The response content type of a generation is undocumented, so `Generate` checks for an MP3's first bytes.
