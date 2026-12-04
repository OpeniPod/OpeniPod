# Themes and the local editor

Run the browser editor on the development computer (Go 1.23 or newer):

```sh
make theme-editor
```

Open <http://127.0.0.1:8765/>. If the port is in use, run
`make theme-editor PORT=8766` and open <http://127.0.0.1:8766/> instead.
Without Make, use `go run ./cmd/theme-editor -port 8766`.
Stop the editor with Ctrl+C in its terminal. The editor uses the player's
Go renderer, not a separate mockup. Tracks and Now Playing show sample music; use the
height, track, playback status and position controls to preview different
states. The real title, cover, battery, system panel and output dimensions
depend on the device. The preview shows the player content without the
system Phosh panel, as on a native Wayland phone. The editor itself starts
in Light mode; use Dark mode / Light mode to switch its appearance.
The browser remembers that preference independently of the phone theme.

Default is a vinyl-first design with a warm dark palette, large artwork,
track details, a touch-seek progress bar and icon playback controls. The
bundled transparent record is currently stationary during playback, with
the tonearm staying over the disc. Its subtle radial background gradient is
shared by the menu screens.
Choose Cover, Vinyl or None for artwork. Start from Default or import a
saved JSON file. Edit colors, text sizes,
track row geometry, Now Playing block order and sizes. Optional album art,
artist, repeat/shuffle labels and the vinyl needle can be hidden. Vinyl
colors can be fixed or selected deterministically from a palette by track
ID. Position changes do not rotate the record. Selecting another sample
track resets the preview position to zero. The needle parks during track
changes and moves into place at the start of playback. On small displays,
artwork and gaps shrink before essential playback controls.

Click Download JSON and give the file a unique basename and theme name.
The player supports version 1 JSON files up to 64 KiB, with validated ranges,
colors and block order. The editor validates imports before applying them.
Older v1 files still load; the legacy seek block and seek_height field
are retained for compatibility but no longer produce on-screen buttons.
Artwork sizes up to 208 logical pixels are supported in the new player.
No theme can run code, load external images or replace the player logic.

## Install on a phone

The player creates `~/Themes` on first launch. On a Nura phone with USB
networking and SSH enabled, connect using a file manager that supports
SFTP, for example Thunar with GVfs SFTP support. Open
`sftp://USER@172.16.42.1/home/USER/Themes/` (replace USER and the address
with your device account and USB address). Copy the downloaded JSON file.
This uses USB networking, not Android MTP. Alternatively:

```sh
scp my-theme.json USER@172.16.42.1:Themes/
```

In OpeniPod, open Settings and activate the Themes row to cycle installed
themes in filename order, including the built-in Default. The catalog is
reloaded when the row is activated. The selected filename ID is saved with
the other playback settings. Missing, unreadable or malformed themes are
skipped; a missing selected theme falls back to Default on startup. Invalid
settings JSON starts with defaults without immediately overwriting the
original file; later settings changes save valid JSON.

The same editor and player work on the development computer. Use
`--themes-dir /path/to/Themes` to test a separate catalog. The normal
settings location is unchanged; `--settings-file` can isolate a test.

## Acceptance

On a development host with Chromium and Node.js 20 or newer, run
`node --experimental-websocket scripts/test-theme-editor-browser.mjs` to
check live rendering and controls in a private headless browser. No npm
packages are required. The script starts and stops its own local editor.

Export two distinctly different designs, for example an album cover above
metadata and a vinyl record below large playback buttons. Import both
files again, check the previews and copy them over USB. Compare the
screens with the chosen preview height, tap the moved playback controls
and tap or drag the progress bar, then test pause/resume and track switching. Restart the player
and verify the chosen theme persists. Remove the selected JSON and restart
again to check Default fallback. Verify native Wayland scaling and Phosh
panel access on the physical phone. Host rendering tests do not replace
these QEMU and device checks.
