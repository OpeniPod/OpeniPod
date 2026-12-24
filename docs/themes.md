# Themes and the local editor

Run the browser editor on the development computer (Go 1.23 or newer):

```sh
make theme-editor
```

Open <http://127.0.0.1:8765/>. If the port is in use, run
`make theme-editor PORT=8766` and open <http://127.0.0.1:8766/> instead.
Without Make, use `go run ./cmd/theme-editor -port 8766`.
Stop the editor with Ctrl+C in its terminal. The editor uses the player's
Go renderer. Tracks and Now Playing show sample music. Use the
track, playback status and position controls to preview different
states. The real title, cover, battery, system panel and output dimensions
depend on the device. The preview shows the player content without the
system Phosh panel, as on a native Wayland phone. Both previews render at 3×
resolution. Dragging and numeric positions use the same logical pixels as
the player. The editor starts in Dark mode. Use Light mode / Dark mode to
switch its appearance. The browser remembers this preference independently
of the phone theme.

Vinyl is the default design with a warm dark palette, large artwork,
track details, a touch-seek progress bar and icon playback controls. The
bundled transparent record rotates clockwise at 45 rpm, gradually spins up
and down when playback starts or pauses, and stops before a new track spins
up. On track changes, the old record slides off to the left. Once it is out
of view, the platter appears beneath it, and the new record replaces it
and slides back in from the left. The platter is hidden outside this transition.
The tonearm rests on the record while playing, parks off-record while paused,
and lifts during track changes. Its subtle radial background gradient is
shared by the menu screens.
Select Built-in Vinyl or Built-in Cassette to apply it immediately, or import
a saved JSON file. These presets match the themes in the player, including the
Cassette palette. Changing **Artwork style** keeps the preset’s colors and
background texture on every screen. Choose Vinyl for a record, Cassette for
a tape player, or None to hide the artwork. Cover shows the current track’s
embedded JPEG or PNG. The editor uses a sample cover. To use your own image,
save it in the track’s metadata with a tag editor.

Mixed designs use an optional `background_style` field (`vinyl` or `cassette`)
and need a player that supports it. Older files without this field keep the
original background inferred from their artwork. The editor preserves
`artwork_align` on import. Drag the artwork in the preview to reposition it.

Edit colors, text sizes, track row geometry, block order and sizes.
Artist and the vinyl needle can be hidden. Playback mode buttons remain
available in every theme. Vinyl colors can be fixed or selected
deterministically from a palette by track ID. The built-in Vinyl theme uses
15 pastel colors and assigns each track a stable color.

The editor shows a still frame. Use Position to seek and Playback to preview
the playing or paused controls. Selecting another sample track resets the
position to zero. **Animate in player** applies when the exported theme is
used in OpeniPod. With motion enabled in the player, the needle moves
onto the record before playback starts, follows the grooves
from the edge toward the center, and lifts off as playback pauses. Seeking
smoothly moves it to the selected groove. Resuming returns it to the saved
groove position. A new track starts at the outer edge. Long track titles and artist names
scroll horizontally, pausing at each end. On small displays, artwork and gaps
shrink before essential playback controls.

The player also includes Cassette, selected through the existing Settings →
Themes row. With no imported files, this switches Vinyl ↔
Cassette. Both share typography, layout and controls. Cassette adds a muted
purple film-grain background and an unbranded teal portable tape player.
The transparent cassette slides into its viewing compartment. The player
frame stays in place and the white/red hubs rotate behind its bezel.
Changing tracks ejects and replaces the cassette. The hubs follow playback
position and stop when paused. The selected theme ID persists between runs.
Disable **Animate in player** for a stationary, fully inserted cassette.

Drag any element directly in **Now Playing**, including artwork, title, artist,
track options, progress, transport, modes and Back. **Arrange controls** lets
you select an element, enter its x and y coordinates in preview pixels, or
nudge it with arrow keys. Hold Shift to move by ten pixels. Turn off **Show
editing guides** for a clean preview. Artwork can sit beneath other elements.
The editor marks a position when the player moves a control to avoid an
overlap. The player calculates the layout for the 240 × 480 preview.

Themes without manual positions stay in version 1. Moving an element saves a
version 2 theme with positions scaled from 0 to 10,000 across the available
screen space, so the layout fits other phone sizes. **Reset element** undoes
one position. **Reset all positions** returns the theme to version 1 and
preserves colors, font sizes and other theme settings.
Version 2 themes require a player update that supports positioned controls.

Click Download theme JSON to save the current design. The editor accepts v1
and v2 JSON files up to 64 KiB and validates them before applying them. V1
numeric values are preserved when imported and exported; the player may apply
minimum sizes or adapt the layout to fit a short screen. Older v1 files still
load. The legacy status and seek order entries remain in JSON but do not
create separate rows. The seek_height field remains for compatibility and
does not add seek buttons.
The legacy show_modes flag is accepted but cannot hide Repeat and Shuffle.
Artwork sizes up to 208 logical pixels are supported in the player.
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
themes in filename order, after built-in Vinyl and Cassette. Version 2
positioned themes need the matching player update installed. The catalog is
reloaded when the row is activated. The selected filename ID is saved with
the other playback settings. Missing, unreadable or malformed themes are
skipped; a missing selected theme falls back to Vinyl on startup. Invalid
settings JSON starts with defaults without immediately overwriting the
original file; later settings changes save valid JSON.

The same editor and player work on the development computer. Use
`--themes-dir /path/to/Themes` to test a separate catalog. The normal
settings location is unchanged; `--settings-file` can isolate a test.

## Acceptance

Start a track, choose Themes → Cassette in Settings, and compare Now Playing
with Vinyl: metadata and controls should stay in place; the cassette
background should become purple and grainy. Use Back from Tracks, Settings
and Now Playing, and tap Repeat and Shuffle directly on Now Playing. Start
another track at zero to see insertion, pause/resume to check the hubs, and
restart to check persistence. Select Vinyl to restore the original record.
Check on the phone or Nura/QEMU before accepting the design.

The focused browser check is
`node --experimental-websocket scripts/test-theme-editor-browser.mjs --cassette`.

On a development host with Chromium and Node.js 20 or newer, run
`node --experimental-websocket scripts/test-theme-editor-browser.mjs` to
check live rendering and controls in a private headless browser. No npm
packages are required. The script starts and stops its own local editor.

Start from both built-in presets and confirm their preview colors and
artwork. Try Cover and None, then import and export a v1 custom design. Drag
Play/Pause, adjust an element with the keyboard and numeric fields, and export
a v2 theme. Import it again and confirm that the positions and Cassette design
remain intact. Compare the screen with the preview, tap the
moved playback controls and progress bar, then test pause/resume and track
switching. Restart the player and verify the chosen theme persists. Remove
the selected JSON and restart
again to check Vinyl fallback. Verify native Wayland scaling and Phosh
panel access on the physical phone. Host rendering tests do not replace
these QEMU and device checks.
