# AGENTS.md — Technical Architecture & AI Developer Guide

This document is the authoritative technical reference for AI assistants and developers maintaining or extending the `discord-mygo-music` plugin.

---

## 1. Core Architecture & Philosophy

- **One Go Bridge**: A single Go binary (`bin/dcmygom-<os>-<arch>`) follows what MyGo Music plays and keeps a Discord activity in step. It replaces the earlier per-platform helper scripts (PowerShell, Python 3, Swift) with one implementation.
- **Three Vendored Dependencies**: `gopkg.in/natefinch/npipe.v2` for Windows named pipes in overlapped mode (syscall stubs for `amd64` and `386` only, so `ipc_windows_file.go` keeps `windows/arm64` on the plain file API), and `github.com/saltosystems/winrt-go` with `github.com/go-ole/go-ole` for reading Windows' media session. The latter is pure Go (`syscall.SyscallN`), so `CGO_ENABLED=0` still holds. Nothing else is added to the standard library.
- **No Runtime Required**: The bridge is a compiled binary shipped in the plugin. The plugin itself still runs in MyGo's JavaScript runtime (`index.js`), which only spawns the binary.
- **Local IPC Only**: Direct named-pipe (Windows) or Unix-domain-socket (Linux, macOS) communication with the local Discord client.
- **Static Builds Only**: Every platform target is built with `CGO_ENABLED=0`, so the same source builds on any machine without a toolchain for the target.

---

## 2. File Structure & Responsibilities

```text
discord-mygo-music/
├── plugin.json               # MyGo Music plugin manifest (permissions, settings, navigation)
├── index.js                  # Host loader: UI rendering, lifecycle, spawns bin/dcmygom.exe
├── internal/cmd/dcmygom/     # Bridge entry point: polling loop, retry queue, shutdown
├── internal/cmd/pack/        # Release packager: one archive per platform into dist/
├── internal/ipc/             # Discord IPC framing and per-OS dial (named pipe / unix socket)
├── internal/session/         # Reads session.json and settings.json, matches queue items
├── internal/media/           # What plays now: playerctl on Linux, session queue elsewhere
├── internal/presence/        # Builds the activity, sanitized for Discord's schema
├── bin/                      # Built bridge for this machine (git-ignored, dev only)
├── dist/                     # dcmygom-<os>-<arch>.zip release archives (git-ignored)
├── scripts/                  # package.sh (every target), build-bridge.sh (this machine)
├── locales/                  # Built-in i18n localization dictionaries (DO NOT MODIFY)
├── LICENSE                   # AGPL-3.0 License
├── PRIVACY.md                # User privacy policy (Local-first, zero telemetry)
├── README.md                 # Concise, user-facing setup & usage documentation
└── AGENTS.md                 # Technical specifications & AI developer guidelines (this file)
```

---

## 3. Platforms & Release Layout

Every platform runs the same Go source. The binary's name follows the platform's
own convention — `bin/dcmygom.exe` on Windows, `bin/dcmygom` on Linux and macOS —
and `index.js` picks it from `host.platform`. Nothing else differs in how the
plugin finds it, so each release archive is self-contained.

### Windows (`internal/cmd/dcmygom`, `internal/ipc/ipc_windows.go`, `internal/media/gsmtc_windows.go`)
- **Discord IPC**: named pipes `\\.\pipe\discord-ipc-0` … `-9` through `npipe`.
- **Media**: Windows' media session (WinRT GSMTC) for the track, artist, album
  and pause, which changes the instant a track does; the queue MyGo writes to
  `%APPDATA%\MyGo Music\session.json` for what only it has — where the track is,
  its page and its artwork.
- **Single instance**: a named mutex (`Local\discord-mygo-music-bridge`), released by the kernel even after a kill.

### Linux (`internal/cmd/dcmygom`, `internal/ipc/ipc_unix.go`, `internal/media/playerctl_linux.go`)
- **Discord IPC**: `net.Dial("unix", ...)` on `$XDG_RUNTIME_DIR/discord-ipc-*`, then `/tmp`.
- **Media**: MPRIS2 through `playerctl metadata`, falling back to `~/.config/MyGo Music/session.json`.
- **Single instance**: `flock` on `/tmp/discord-mygo-music.lock`.

### macOS (`internal/cmd/dcmygom`, `internal/ipc/ipc_unix.go`)
- **Discord IPC**: `net.Dial("unix", ...)` on `$TMPDIR/discord-ipc-*`, then `/tmp`.
- **Media**: the queue MyGo writes to `~/Library/Application Support/MyGo Music/session.json`.
- **Single instance**: `flock` on `$TMPDIR/discord-mygo-music.lock`.

> MyGo writes `session.json` only every 30 seconds (`sessionEvery` in its
> `internal/app/session.go`), so the queue alone makes a track change lag by up
> to half a minute. GSMTC is what makes Windows instant. The session's position
> is always 0 — MyGo doesn't publish it — so `timestamps` still come from the
> queue, and the bridge pins the start rather than reading the clock each tick.
>
> macOS has no equivalent binding here (MediaRemote); it follows the queue, and
> a track change shows at the next write.

---

## 4. Discord IPC Protocol Specifications

### Binary Frame Structure
Every Discord IPC message consists of an **8-byte header** followed by a **UTF-8 JSON body**:
1. `Opcode` (Int32 Little-Endian, 4 bytes):
   - `0`: `HANDSHAKE` (client → Discord)
   - `1`: `FRAME` (bidirectional: `READY`, `SET_ACTIVITY`)
   - `2`: `CLOSE` (bidirectional)
   - `3`: `PING` (Discord → client)
   - `4`: `PONG` (client → Discord)
2. `Length` (Int32 Little-Endian, 4 bytes): Byte length of the JSON payload.
3. `Payload` (Byte array, `Length` bytes): Compact JSON string.

### Handshake Lifecycle & Startup Race Condition Prevention
1. The bridge immediately sends `Opcode 0`: `{"v":1,"client_id":"<ID>"}` upon connection.
2. The bridge **must not** consider the session active until Discord responds with `Opcode 1` containing `"evt":"READY"`.
3. **Critical Rule**: When media is detected before Discord responds with `READY`, keep it in the bridge's `current` field. The moment `READY` is received, clear the activity key and immediately send the cached track. Do not consume the activity key before handshake completion.

---

## 5. Timeline, Buttons & Artwork Rules

### Timeline Progress Bar Invariance
- Discord renders progress bars client-side based on `timestamps.start` and `timestamps.end`.
- Constantly advancing `timestamps.start` resets the scrubber to `00:00`.
- **Invariant Start Formula**:
  $$\text{startSec} = \text{now} - \text{Round}(\text{position})$$
- The bridge pins the start to the track it is on (`activeStartTime`) for as long as the position stays consistent, so the bar does not drift or reset.
- **Seek Detection**: the presence is only rebuilt for a playing track when
  $$|\text{newStartSec} - \text{lastStartSec}| \ge 2\text{ seconds}$$
- Paused activity carries **no** `timestamps`, so Discord does not count on.

### Action Buttons
1. **Button 1 (`Listen on {Source}`)**:
   - Points to the track's public web URL.
   - Synthesize online URLs if missing but ID is available:
     - `youtube-music` / `ytmusic` → `https://music.youtube.com/watch?v={id}`
     - `spotify` / `mygotify` → `https://open.spotify.com/track/{id}`
     - `netease` / `163` → `https://music.163.com/#/song?id={id}`
     - `bilibili` → `https://www.bilibili.com/video/{id}`
   - **Omission Rule**: If the source is `local`, `file`, `offline`, `library`, or the URL is not `http(s)://` (including `localhost`), **omit Button 1 entirely**.
2. **Button 2 (`Download MyGo Music`)**:
   - Always present: `https://music.egoist.dev/`.

### Album Art Resolution & Fallback
1. Prefer the track's own `imageUrl`, then `album.imageUrl` from the matched `session.json` item.
2. If missing, null, or a local `file:///` path, fall back immediately to the default icon (`https://raw.githubusercontent.com/egoist/mygo-music/main/resources/icon.png`) with zero blocking network delay.
3. **Cache Key Requirement**: the cover URL **must** be part of the activity key. When a cover resolves from the default to real artwork, the changed key forces an immediate Discord update.

### Multi-Stage Retry Queue
When a track begins playing, a media session may signal before `session.json` is flushed.
- If online details, a direct track URL, or the real cover are not resolved on the first tick, schedule retries at `[200ms, 500ms, 1s, 2s, 4s, 8s]`.
- On each retry, re-read `session.json` with `force = true` and send again if it enriched.
- A retry reschedules itself only while the details are still missing.

---

## 6. MyGo Music Lifecycle & Navigation Requirement

- MyGo Music plugins run within an isolated host environment.
- The entry point `index.js` exports `played({ id })`, `home()`, and `browse({ page })`.
- Because MyGo Music does not automatically execute background scripts on cold app start without user navigation:
  - Users must click the top-left source dropdown menu and select **Discord Rich Presence** (or **Discord Status**) once per app session to trigger `home()`, which spawns the Go bridge.
  - After spawning, the bridge runs independently as a system process and follows MyGo's queue regardless of which source is selected.

---

## 7. Developer Rules & Working Guidelines

1. **Development Directory**: All development occurs in `discord-mygo-music-dev`. Never modify `discord-mygo-music` (production) unless explicitly instructed by the user to sync.
2. **Locales Protection**: Never modify or delete files inside `locales/` (`en.json`, `en-US.json`, `id.json`, `id-ID.json`).
3. **No External Dependencies**: Never add `npm`, `pip`, or Go modules beyond the standard library, except `gopkg.in/natefinch/npipe.v2` for Windows pipes and `github.com/saltosystems/winrt-go` (with its `go-ole` dep) for Windows media sessions. Any build-tag split they need must keep all six release targets compiling.
4. **Single-Instance Guarantee**: The bridge must keep one instance per machine with an OS-held lock (named mutex or `flock`), never by killing a PID read from a file. A pid file is a note only.
5. **One Bridge Path**: `index.js` always spawns `bin/dcmygom.exe` on Windows and `bin/dcmygom` elsewhere. The extension is the only thing that follows the platform; never reintroduce per-platform folders or loader branches.
6. **Self-Contained Releases**: each release archive (`dcmygom-<os>-<arch>.zip`) holds the whole plugin — `plugin.json`, `index.js`, `locales/`, `assets/`, the docs, and that platform's bridge in `bin/` — with the manifest at the archive root. MyGo's installer picks the asset whose name holds its `GOOS` and `GOARCH`, so the name must keep that form, and the bridge must keep its executable bit in the archive.
7. **Cross-Platform Manifest**: `plugin.json` names the bridge as `bin/dcmygom*`, never with a `.exe`, because one manifest serves every platform.

---

## 8. Debug Mode & Discord RPC Schema Sanitization

### Debug Flag & Diagnostic Trace
- **Flags**: the bridge accepts `-debug`, `--debug`, `-d`, or the environment variable `DISCORD_RPC_DEBUG=1`.
- **Plugin Setting**: `debugMode` in `plugin.json` passes the `-debug` flag when spawned.
- **Verbose Output**:
  - Emits `[discord-mygo-music-debug]` logs detailing session matches, source resolution, retry scheduling, and raw `SET_ACTIVITY` frames.
  - Logs Discord RPC errors (`evt: "ERROR"`, Error Code `4000`, etc.).

### Strict Discord RPC Schema Sanitization
Discord RPC rejects payloads with Code `4000` if constraints are violated. `internal/presence` enforces:
1. **`details` (Title)**: Length between 2 and 128 characters (padded if < 2, cut to 125 + `...` if > 128).
2. **`state` (Artist)**: Discord **does not allow** an empty string `""`. If the artist is empty or < 2 characters, **omit the `state` key entirely**. If longer than 128, cut to 125 + `...`.
3. **`assets.large_image`**: Must be a valid `http://` or `https://` URL. Local `file:///` paths are filtered out and replaced with the default icon.
4. **`assets.large_text`**: Length between 2 and 128 characters.
5. **`buttons`**: Maximum 2 buttons. Label length ≤ 32 characters. URL length ≤ 512 characters (must match `^https?://`).

### Graceful Shutdown (Ctrl+C & Process Exit)
The bridge catches `os.Interrupt`/`SIGTERM` and, in a `defer`-style path, sends `SET_ACTIVITY` with `activity: null`, flushes and closes the socket, and removes the pid file, so Discord clears presence instantly on exit.

- **The write must be bounded.** On Windows a write to a pipe whose reader stopped blocks forever, which hung the process exactly after `Shutting down the bridge...`. Windows named pipes go through `npipe` in overlapped mode, so `ipc.Conn.Send` sets a 2 s write deadline.
- **Shutdown is bounded regardless.** `shutdown` writes the final frame in a goroutine and gives up after `shutdownBudget` (2.5 s), because a console closing gives the process only a few seconds before Windows ends it. It then hangs up and logs `Bridge shutdown complete.`.
- **`windows/arm64` uses the file API.** `npipe` ships syscall stubs for `amd64` and `386` only; `ipc_windows_file.go` keeps that target building, which is why the six-target cross-compile is part of verification.

---

## 9. Build & Verification

```bash
go build ./...          # compile
go vet ./...            # static checks
go test ./...           # unit tests (session matching, presence schema)
scripts/package.sh      # every platform archive into dist/
scripts/build-bridge.sh # this machine's bridge into bin/, for developing
```

Tests must stay focused on observable behavior: session matching, source labeling,
schema sanitization, and the absence of a timeline while paused.
