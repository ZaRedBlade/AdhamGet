# AdhamGet dev log

Notes on how AdhamGet was built: what was decided and why, and what went wrong. Written from the actual work, not polished after the fact. The commit history follows the order of the layers (engine, UI, API, edit link, logging, extension, installer), not a day by day diary.

## Decisions

**Go, standard library only.** The target is Windows, but the code was written and tested on Linux. Go cross compiles to a single `.exe` with no runtime to install, and the engine needs nothing beyond `net/http`. No third party modules means the build also works offline.

**The UI is a local web page.** A native Windows toolkit would need cgo or a heavy dependency, and it could not be built or looked at from Linux. Instead the app serves the UI on `127.0.0.1:6412` and opens it in Edge or Chrome in app mode, so it looks like a window. This also gives Arabic right to left layout for free, and the browser extension talks to the same local API. The cost: it needs Edge or Chrome (Edge ships with Windows 10 and 11), and it is not a native window. If neither is found it opens the default browser.

**Segments and the part file.** A `Range: bytes=0-0` request finds the size and whether ranges work. The file is split into equal segments, one goroutine each, writing with `WriteAt` into a preallocated `.agpart` file. Each segment stores how many bytes are done, so resume is "ask for `start+done` to `end`". When all segments are complete and the total matches the size, the part file is renamed. Small files get fewer segments (one per 256 KiB).

**Retries.** 404, 403, 401 and 410 are treated as final: the link is dead and the user should edit it. Other errors retry up to 6 times with a growing delay; the counter resets when a retry made progress.

**No Range support.** If the server answers 200 to a range request, that is fatal for a segmented download. A server that does not advertise ranges at all is downloaded on one connection, and the download restarts from zero on resume because it cannot do better.

**Edit link keeps the bytes.** When a URL is edited, the next run probes the new link first. Same size and range support: keep the segments and continue. Different size: delete the part file and start over, because mixing bytes from two different files would silently corrupt the result. Known limit: two different files of the same size look the same to this check. There is no hash comparison because most links do not publish one.

**Local API guard.** Any web page can send requests to `127.0.0.1`, and DNS rebinding can make a hostile page look same origin. So the server accepts only `127.0.0.1` or `localhost` as Host, writes need a custom `X-AdhamGet` header (browsers will not send it cross origin without a preflight), and cross origin requests are allowed only from browser extension origins. This is tested.

**Logging.** Plain text lines, four levels, one rotating file (1 MiB, 5 old files) in `%LOCALAPPDATA%\AdhamGet\logs`. URLs are logged without query string or credentials, because download links often carry one time tokens. The log has its own mutex so the many segment goroutines can write safely (tested with `-race`).

**Installer.** A small Go program that embeds the app and extension. It installs per user into `%LOCALAPPDATA%\Programs\AdhamGet` so no admin prompt is needed, creates shortcuts and the Add/Remove Programs entry, and copies itself as `Uninstall.exe`. Shortcuts and message boxes go through PowerShell with `-EncodedCommand` so Arabic text survives the command line. It is not code signed (that needs a paid certificate), so SmartScreen warns.

**Extension.** Manifest V3. Chromium browsers need `background.service_worker`; Firefox needs `background.scripts` and a gecko id, so there are two manifests and the same scripts. Firefox can only load it temporarily without Mozilla signing.

## Problems and fixes

- **Pause then resume could overlap with the old workers.** Cancelling a download does not stop its goroutines instantly, so a quick Resume could start a second set writing to the same file. Caught while designing the state machine, not from a crash: `Resume` and `UpdateURL` wait for the previous run to end first.
- **The dead link test passed for the wrong reason.** The first version of the test "expired" the link after the download had already finished, because connections already open keep serving. The test server now aborts in flight requests when the link dies, and the test also checks that the new link served only the missing bytes (8.26 MB of 10.49 MB), not the whole file.
- **Arabic and numbers mixed in the table.** Sizes like "16.9 MB · 42%" showed in the wrong order inside a right to left table. Found by rendering the page in headless Chrome and looking at the screenshot; fixed with `direction: ltr; unicode-bidi: isolate` on numeric cells.
- **A plain Python `http.server` does not support Range.** Used for a first demo, it showed the single connection fallback working, which is why that fallback has a test of its own.
- **Secrets in URLs.** Logging the URL as is would put one time tokens in a file on disk. URLs are stripped to scheme, host and path before logging, and a test checks that a token never reaches the file.

## 1.2: per-download window

Adham asked for each download to have its own window with size, downloaded amount, speed and time left, like IDM. The window is a second page (`dl.html`) that polls a new `/api/item` endpoint every 0.7 s. The server opens it for each new download in the same Edge/Chrome app mode as the main window, up to 5 at once, and remembers which windows are polling so it never opens two for one download. A Settings checkbox turns the auto-open off. The first version also showed the link under the file name; Adham asked to hide it, so it is gone. Cancel pauses the download and closes the window.

Tested on Linux only: `go test -race` (new tests for the item API, one window per download and the off setting) and headless Chrome screenshots against a throttled local server. Not yet tried on Windows: the real pop-up window size, `window.close()` in an app window, and resizing when details are hidden.

## Extension 1.1.0: fewer confusing errors

Adham said the extension sometimes shows an error but could not recall the text, so this came from reading the code. The notification said "start the app" for every failure, including a link the app refuses (chrome://, blob:, data:) or a server error. Requests had no timeout and could hang. The popup used callbacks on the `browser` namespace, which Firefox does not support. Now: only http/https links are sent, requests time out after 5 s and retry once, each failure has its own Arabic and English message, and the popup uses promises.

Tested with a Node script that runs `background.js` against a mock server (bad scheme, 400, a 500 then success, a hang, app down). Not tested in a real browser or against the real app.

## Verification

Automated tests run on Linux with `go test -race`. A 27.5 MB real file over HTTPS with 8 connections matched a curl download (same SHA-256). The UI was rendered in headless Chrome and inspected.

Not verified on Windows (no Windows machine was available): installer run, shortcuts, uninstall, the Edge/Chrome app window, start with Windows, the embedded icon, extension loading in each browser, and behaviour of Windows file locking during rename.

## 1.3: video downloads

Why yt-dlp and not "sniff the network": YouTube and most big sites never expose a plain file URL. They stream separate video and audio pieces behind signed, short lived addresses, and the player swaps in ad streams on the same element. Only something that reads the player data (yt-dlp) gets the real video reliably, and it extracts the main video by construction, so ads are not in its result. Network sniffing in the extension still covers ordinary sites that serve a plain mp4, HLS or DASH file, where it is faster (the app's segmented engine) and needs no extra tool.

Ad handling is layered: refuse by address (app and extension share the same rules), skip players in ad containers (extension), drop ad entries on multi-player pages (app), and flag very short clips next to a long one. `yt-dlp` runs with `--ignore-config --no-exec`, the URL goes after `--`, and the format selector is built from a fixed set, never from request text.

## Not built

Capturing every browser download automatically, scheduling, speed limits, and proxies beyond the system proxy settings.

## 1.5: the activation lock came out

AdhamGet was locked in 1.4 with the same device-bound key system as the programs Adham sells. That was the wrong call for this one: the repository is public and open source, so anyone reading the code could see a lock they cannot get a key for, and anyone building from source got a program that refused to run. A lock only makes sense where the program is sold; here it just kept people out of their own build. 1.5 deletes the whole layer: `license.go` and the per-platform device code files, the activation page, the gate around every route, the `-licence-status` flag and the Windows CI checks that asserted a fresh install stays locked. The routes are gone rather than stubbed, so a locked build cannot creep back unnoticed, and `app/open_test.go` fails if the app ever stops serving the UI without a key. Existing `license.key`/`license.state` files are left on disk untouched and simply ignored. The selling programs (Mahalati, Qahwati, Daftari, ClinicPro, EduCenter) keep their activation; nothing of theirs was touched.
