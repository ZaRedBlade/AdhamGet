# AdhamGet browser extension

Sends the link you right-click (or the current page) to the AdhamGet app running on the same computer.
It talks to `http://127.0.0.1:6412` only. Start the AdhamGet app first.

## Chrome, Edge, Brave
1. Open `chrome://extensions` (or `edge://extensions`, `brave://extensions`).
2. Turn on Developer mode.
3. Load unpacked, choose this `extension` folder.

## Firefox
Firefox needs `manifest.firefox.json` as the manifest:
1. Copy this folder, and in the copy replace `manifest.json` with the contents of `manifest.firefox.json`.
2. Open `about:debugging#/runtime/this-firefox`, click Load Temporary Add-on, pick the copied `manifest.json`.

A temporary add-on is removed when Firefox closes. A permanent Firefox install needs the add-on to be signed by Mozilla, which this project does not do.
The release zip already contains the two ready-made folders (`Extension\Chrome-Edge-Brave` and `Extension\Firefox`).

## Use
Right-click a link, image, video or page and choose "Download with AdhamGet", or click the toolbar icon and paste a link.

## Version 1.1.0
Clearer error messages (app not running, link not supported, app not responding), a timeout with one retry, and a popup that works in Firefox. Only http and https links can be sent.

## Version 1.2.0
Finds the video on the page and offers it in the popup (badge shows how many). Ad players and ad files are skipped. The extension now asks for access to all sites and web requests so it can see media files; it only keeps a list per tab in session storage and sends nothing anywhere except to the AdhamGet app on this computer.
Test: `node extension/test/e2e.js` (needs Chrome, a built app at /tmp/ag and test pages, see the file header).
