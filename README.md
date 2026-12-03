# Discord Rich Presence for MyGo Music

Unofficial **Discord Rich Presence (RPC)** plugin for [MyGo Music](https://github.com/egoist/mygo-music).  
Runs out-of-the-box with **zero external dependencies**

## Preview

![Preview](assets/preview.png)

## Quick Start

> [!IMPORTANT]
> **Activating Rich Presence**:  
> Each time you start MyGo, open **Discord Rich Presence** once from the source menu in the top-left. After the helper starts, switch back to the Music source (or your preferred source like YouTube Music, Spotify, etc.) and play a track.

![Menu](assets/top-left-menu.png)

1. In MyGo Music, go to **Settings > Plugins** and enable **Discord Rich Presence**.
2. Click the source dropdown menu in the top-left corner and select **Discord Rich Presence**.
3. Switch back to your music source and start playing. Your Discord status will updated.

## Features

- **One Go Bridge**: A single compiled binary for Windows, Linux, and macOS, using only the Go standard library. No PowerShell, Python, or Swift at runtime.
- **Accurate Real-Time Timeline**: Invariant seekbar calculation prevents progress bar resets and jumping.
- **Dynamic Buttons**:
  - **Listen on {Source}**: Direct link to YouTube Music, Spotify, NetEase, etc.
  - **Download MyGo Music**: Direct link to [https://music.egoist.dev/](https://music.egoist.dev/).
- **Automatic Album Art**: High-resolution artwork display, with a default icon when a track has none.

## Configuration

In **Settings > Plugins > Discord Rich Presence**:

- **Discord Application ID**: Customize your Discord Developer Application ID (Default: `631447533323026432`).
- **Debug Mode**: Enable verbose diagnostic logging in the plugin Debugger tab or via `-debug` CLI flag for troubleshooting presence issues.

## Documentation & Policies

- **Privacy Policy**: See [PRIVACY.md](PRIVACY.md) for local IPC and data handling details.

## Building the Bridge

The bridge is Go, standard library only. Each release is one archive per platform
and architecture — `dcmygom-<os>-<arch>.zip` — holding the whole plugin with that
platform's bridge inside `bin/` (`dcmygom.exe` on Windows, `dcmygom` elsewhere).
To build them all into `dist/`:

```bash
scripts/package.sh
```

For local development, build this machine's bridge into `bin/`:

```bash
scripts/build-bridge.sh
```

## License

[AGPL-3.0 License](LICENSE)
