<p align="center"><img src="assets/adhamget-logo.png" alt="AdhamGet" width="420"></p>

# AdhamGet

A download manager for Windows in the spirit of IDM, built by Adham Elzorkani. It splits a download over several connections, pauses and resumes, keeps a queue, and takes links from your browser through a small extension. The window is a real Windows window (Win32), not a web page inside a program: no browser, no webview. Arabic first, with English one click away.

AdhamGet is free and open source: the whole program is in this repository, and it runs with no activation key, no device code, no account and no server. Download it and run it.

![AdhamGet window](assets/screenshot.png)

The download window, one per download. Both screenshots come from the test environment (Windows under Wine on Linux), not from a real Windows PC.

<p align="center"><img src="assets/download-window.png" width="420" alt="AdhamGet download window"></p>

## What it does

- Segmented downloads: up to 32 connections per file over HTTP and HTTPS.
- Pause and resume, also after the app is closed. Progress is stored in `downloads.json` next to a `.agpart` file.
- Queue with a limit on simultaneous downloads (default 3), speed, progress and time left.
- Automatic retry when a connection drops. A server that ignores Range requests falls back to one connection.
- **Download window** (1.2): each download opens its own small window, like IDM, with file size, downloaded amount, transfer rate, time left, resume support, a map of the file parts and one row per connection. It can be turned off in Settings. Exercised in the Wine test environment only; not yet tried on a real Windows PC.
- **Edit link**: if a link expires or gets locked, edit the URL on that item. If the new link points to a file of the same size that supports ranges, the download continues from the bytes already on disk. If the file differs, it starts over.
- Browser extension for Chrome, Edge, Brave and Firefox: right click a link, choose "Download with AdhamGet".
- Real log file with rotation (see Logs below).
- Installer for Windows with Start menu and desktop shortcuts and an uninstaller. No admin rights needed.

## Video downloads (new, not released yet)

Paste a page link in Add download and press "Find video", or open a page with the extension installed and click the toolbar icon. For YouTube and other sites the app uses [yt-dlp](https://github.com/yt-dlp/yt-dlp) to read the page's real player data, so the video you get is the video, never an ad. Direct files and HLS/DASH streams the extension sees on the network are listed too.

How ads are kept out: ad servers and ad paths are refused by address; players inside ad containers are skipped by the extension; on a page with several players the ad creatives are dropped before anything is offered. Honest limits: an ad stitched into the same stream as the video on the server side (some live and HLS streams) cannot be told apart, and an ad with a harmless address, outside any ad container, on a page with no other signal can still be listed.

Quality above what a single file offers (most YouTube HD) needs ffmpeg to join video and audio. On Windows the app downloads ffmpeg once; elsewhere install it. If a site says "sign in" or "not a bot", pick your browser under Settings > Browser cookies.

## Install (Windows)

1. Download `AdhamGet-<version>.zip` from the Releases page and unzip it.
2. Run `AdhamGet-Setup.exe`. The build is not code signed, so Windows SmartScreen may warn: click More info, then Run anyway.
3. Open AdhamGet from the Start menu. There is nothing to activate. Load the extension as described in [extension/README.md](extension/README.md).

The app opens its own Windows window; nothing else has to be installed for it. The download engine listens on `127.0.0.1:6412` only, so the browser extension can hand it links.

## Logs

`%LOCALAPPDATA%\AdhamGet\logs\adhamget.log` (Start menu shortcut: "AdhamGet logs"). One line per event with a timestamp and level: queued, probe result, resume, pause, link edited, segment retries, done, errors, and blocked API requests. Files rotate at 1 MiB and 5 old files are kept. Set `ADHAMGET_LOG_LEVEL=debug|info|warn|error` to change the level. Query strings and credentials in URLs are never written to the log.

## Build and test

Needs Go 1.21 or newer. The window uses [github.com/lxn/walk](https://github.com/lxn/walk) on Windows; the engine and the API keep building on Linux and macOS without it, where the window is a stub. The window itself is Windows-only on purpose: a second UI to maintain is how a program rots.

```
cd app
go test ./...          # engine, API, edit link and logger tests
go build -o adhamget . # engine + API on Linux/macOS, handy for development (no window there)
./adhamget -cli https://example.com/file.zip -n 8   # download without the window
```

`bash build.sh` runs the tests, cross compiles the Windows app and installer and writes `dist/AdhamGet-<version>.zip`.

## Tested and not tested

Tested (automated, on Linux): segmented download with hash check, pause and resume, resume after restarting the manager, dropped connections, servers without Range support, errors, the queue limit, the API guard, edit link on a dead link (continues instead of restarting) and on a different file (restarts), and the logger. A 27.5 MB file was also downloaded over HTTPS with 8 connections and matched a curl download byte for byte.

Video downloads: tested on Linux with local pages (ad player plus main player, direct mp4, HLS), the real yt-dlp, and headless Chrome with the extension loaded (`extension/test/e2e.js`). YouTube itself was not downloaded in testing because YouTube blocked the test server with a bot check.

The native window was exercised in a Windows environment under Wine, by mouse and keyboard: the splash, the main window with a live download, Add download, Settings, Edit link, About and the per-download window, each checked on screen. Arabic text is rendered reversed by that test bed, so how Arabic shapes on a real Windows PC is still unverified.

Not tested on a real Windows machine: running the installer, shortcuts and uninstall, the window on real Windows (fonts, Arabic shaping, high DPI), start with Windows, the embedded icon, and loading the extension in each browser. See [docs/DEVLOG.md](docs/DEVLOG.md) for details and the design decisions.

## Report a problem

If something breaks, write to Adham at **Elbrensh9@gmail.com**.
Please include:
- what you were doing and what you expected
- the exact error text, or a screenshot
- your Windows version and browser (Chrome, Edge, Brave or Firefox) and their versions
- the AdhamGet version (shown in the app) and the log file from `%LOCALAPPDATA%\AdhamGet\logs`

The log keeps URLs without the query string, but check it for anything private before you send it. Fixes are listed in [CHANGELOG.md](CHANGELOG.md).

## Layout

| Path | What |
| --- | --- |
| `app/` | The program (Go): download engine, local API, native Windows window, logger, tests |
| `extension/` | Browser extension (Manifest V3; Chromium and Firefox manifests) |
| `installer/` | Windows setup program |
| `assets/` | Logo, icon, screenshots |
| `docs/DEVLOG.md` | Design decisions and problems solved |
| `build.sh` | Tests, build and release zip |

## License

MIT, see [LICENSE](LICENSE). Copyright (c) 2026 Adham Elzorkani (ZaRedBlade).
Use it, change it, ship it, sell it, keep the copyright line.
