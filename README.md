# OpeniPod

OpeniPod is an iPod-inspired player for local music on Linux phones running
Nura (formerly postmarketOS). The Redmi 4X and Google Pixel 4a are our
physical test targets. The desktop app runs on Linux and macOS for development
and keyboard testing. The [Nura guide](docs/phone.md) covers running the player
in QEMU and on a phone.
See [product direction](docs/product.md) for priorities and acceptance.

The current Go app provides a graphical window, a local music library,
MP3 and FLAC playback, and persistent volume, equalizer, repeat and shuffle
settings. Use the keyboard to develop and test on a laptop or in QEMU.

Tap the heart beside a track in Library or open the **…** menu in Now
Playing to add or remove a favorite. Open **Favorites** on Home and choose
a song to play just that collection. Favorites are saved between sessions.

Use **+** beside a Library song or **… → Add to Queue** in Now Playing
to request the next song. **Queue** on Home shows your requests followed
by the upcoming songs from the current collection.

## Use a phone as a dedicated player

Follow the [Phosh player installation and recovery guide](docs/phosh-player.md)
to boot Nura into a lock screen, OpeniPod and a limited system shade. It
includes the required package, user services, exact panel setup and rollback.
For a normal desktop with optional autostart, see [Phosh autostart](docs/phosh.md).

## Customize the design

Run `make theme-editor` and open <http://127.0.0.1:8765/>.
If the port is occupied, use `make theme-editor PORT=8766` instead.
Start with Vinyl or Cassette, or import a JSON theme. Drag individual
controls directly in Now Playing. Check the result at different screen
heights, download the JSON file, copy it to `~/Themes`, and select it in
Settings → Themes. See the [theme guide](docs/themes.md) for USB transfer,
preview and validation.

## Build and run

Go 1.23 or newer is required. On Linux, building requires a C compiler, `pkg-config`, and ALSA development headers. Install the dependencies for your distribution:

```sh
# Debian or Ubuntu
sudo apt install build-essential pkg-config libasound2-dev

# Fedora
sudo dnf install gcc pkgconf-pkg-config alsa-lib-devel
```

On macOS, install Go 1.23 or newer and the Xcode Command Line Tools if they are
not already installed (`xcode-select --install`). No X11 server or ALSA
packages are needed; the desktop window and audio use native macOS backends.

Then build or run:

```sh
go build ./cmd/player
go run ./cmd/player
```

`make run` starts the same graphical player. `--platform desktop` is the
default; it uses X11 or XWayland on Linux and a native window on macOS.
On Linux ARM64 and x86-64, use `--platform wayland` for native Wayland
output with GTK 3 installed at runtime. See the [Nura guide](docs/phone.md)
for native Phosh sessions.
The terminal remains occupied until the window is closed or `q` is pressed.
The initial size is 480×640; `--scale` accepts 1..4 and defaults to 2.
The layout adapts to the window size; native Wayland renders at the scale
reported by GTK.

To load music from a directory and its subdirectories, or to set the initial
window scale:

```sh
go run ./cmd/player --music-dir "/path/to/Music" --scale 2
```

The filesystem library stores a versioned, root-specific index at
`<cleaned-absolute-music-root>/.openipod-library.json`. On the first load, a
missing index triggers a recursive scan and an atomic index save. Later loads
read the index only; they do not walk the directory or stat tracks. New,
changed, or deleted files appear after opening **Settings** from Home with
`j` or ↓, pressing Enter, choosing **Update Library**, and pressing Enter
again. The update scans in the background and atomically replaces the index
on success. An Updating indicator stays visible while navigation and playback
controls remain available. Repeated requests during the scan are ignored, and
quitting cancels the scan. There is no automatic scan or filesystem watcher.

If a cached index was created for a different music-directory path (for
example, on another operating system), the UI shows an error rather than
silently rescanning. Choose **Settings → Update Library** to scan the selected
directory and replace the index.

The library indexes regular files with `.mp3`, `.flac`, `.wav`, `.ogg`, `.m4a`,
and `.aac` extensions, ignoring case; MP3 and native mono/stereo FLAC files
support playback, pause, resume, and seeking. Playback selects the decoder from the
file contents, including when the extension differs from the format.
Scans read title, artist, album, track number and, where available, duration
into the library index. Missing or blank titles fall back to filenames including
extensions; missing artist, album and track number remain empty/zero.
MP3 and ADTS AAC use ID3v1/ID3v2 tags (`github.com/dhowden/tag`); FLAC and
Ogg Vorbis/Opus/FLAC use Vorbis comments; M4A uses iTunes metadata; WAV uses
RIFF INFO or embedded ID3. Damaged optional tags produce a diagnostic warning
and keep the recognized audio file in the library.
Duration comes from stream/container headers or audio frame counts without
decoding samples; unknown duration remains zero. At playback, the audio decoder
supplies the playing track's duration to Now Playing.
Files are sorted lexicographically by path within the directory. Each track
has an absolute, cleaned path and a stable ID derived from that path. Renaming
or moving a file changes its ID. Symbolic links inside the directory are
skipped. The music root must be writable for the first scan and manual
updates; cached startup loads only need a readable index.

During scans, extensions only select candidates; the contents must also be
recognized as supported audio: MP3 (MPEG Layer III), native FLAC, RIFF/WAVE,
Ogg (Vorbis, Opus, or FLAC), M4A/MP4 with an audio track, or AAC with ADTS
framing. MP3 and AAC require two consecutive audio frames; the other
recognizers check mandatory format headers. MP4 parsing uses
`github.com/abema/go-mp4`, and MP3 uses `github.com/tcolgate/mp3`.
Unrecognized files (including text renamed to an audio extension and video-only
MP4 renamed to `.m4a`) are skipped with a warning containing the path and
reason. Missing song tags do not prevent recognition. This recognizes the
format without decoding or checking the entire file for damage. Existing index
entries and metadata are read again only after Update Library. Older indexes
remain usable; choose Update Library to populate their metadata and duration.

An empty directory or one containing only unsupported files gives an empty
track list. A missing directory, a file supplied as the directory, or a read
error displays a library error without loading a partial list. A malformed,
root-mismatched, or incompatible index is a visible startup error; the
application does not silently rescan it. Choose Update Library to recover.
Refresh failures retain the current in-memory track list and saved index.

Without `--music-dir` (or with an empty value), the library uses `~/Music`.
If that directory is missing or unreadable, the UI shows a library error.

## Browse by artist or album

Home includes **Artists** and **Albums**. Select an artist to see their albums,
then select an album to browse its tracks; Albums opens the full album catalog.
Scroll Home vertically for more sections. Swipe up or down to page through
artist and album lists.
Tracks within an album follow their positive track numbers, with unnumbered
tracks last and paths breaking ties. Missing tags appear as **Unknown artist**
or **Unknown album**. Identically titled albums from different artists remain
separate; grouping uses the track artist tag, not album-artist or disc tags.

Selecting a song in an album starts playback within that album: Next/Previous,
Repeat and Shuffle all stay inside it. Browsing other groups leaves the active
album unchanged. Select a song in Tracks or Search for full-library playback.
Back follows the artist/album hierarchy. Catalogs use loaded metadata without
rescanning or changing the saved index. The selected album is session-only;
after restart, Continue listening restores the track in full-library mode.

## Search the library

Open **Tracks → Search**, or press `/` in Tracks. Type a title, artist, or
album. Use the system keyboard in Phosh, the built-in **EN/RU/123** keyboard
in other sessions, or a physical keyboard. Matching ignores case and
supports Cyrillic; all words in the query must appear somewhere in the track's
title, artist, or album. The order follows the library, with no ranking or
automatic filesystem scan.

Matches update as you type. **Done** or Enter finishes editing and shows the
results; select a result to play it. Tap the query field to edit it again,
use **Del**/Backspace to remove the last character, or **Clear** to reset it.
Back returns to the complete track list. The query stays available during the
session but is not saved between launches. Search does not change the playback
order, Repeat, or Shuffle; Next/Previous still use the full library.

While editing, letters such as `j`, `k`, `q`, and Space enter text instead of
triggering playback shortcuts. Escape returns to Tracks; Ctrl+C still quits.

Tap **ONLINE** to submit the current query directly to Internet Archive.
Deezer provides a metadata fallback. Only eligible single MP3 recordings
marked CC0 on Internet Archive have a **Download** button. See the
[online search guide](docs/controls.md#online-search).

## Saved settings

Settings are restored on startup and saved 500 ms after the last change.
The last played track and position are checkpointed during playback (every
five seconds when the position changes) and pending changes are saved before
shutdown. On startup, an available last track is prepared in pause at the
restored position. Home selects **Continue listening** and shows the track
and position. Press Enter or tap the track at the top to resume in Now Playing. If the track has been
removed or can no longer be decoded, the app opens normally and allows
selecting another track. On Linux the default
file is `$XDG_CONFIG_HOME/openipod/settings.json`, or
`$HOME/.config/openipod/settings.json` when `XDG_CONFIG_HOME` is unset.
Use `--settings-file /path/to/settings.json` to choose another location.
A missing file starts with default settings (volume 50%, equalizer off); an invalid file causes
a startup error. Parent directories are created on the first save.

Open **Now Playing → ⋯ → Equalizer** and select **Off**, **Bass boost** or
**Vocal**. The selected preset applies
to the current and subsequent tracks without restarting playback or changing
the volume setting. It also works while paused and is restored after a restart.
Older settings files without an equalizer field use Off; an unknown preset
falls back to Off.

Off leaves audio unchanged. Bass boost emphasizes low frequencies; Vocal
emphasizes the speech range. Enabled presets reserve headroom to avoid overload,
so their overall loudness can be lower than Off. No additional audio dependency
is required.

Use **Settings → Volume** to adjust the player volume. The physical phone
buttons change the system volume in Phosh. Now Playing provides **Repeat**
and **Shuffle**. Repeat cycles **Off → All → One → Off**. Shuffle toggles a
per-pass random order without duplicate tracks. Repeat One takes priority at
automatic completion, but manual Next/Previous still work. With Repeat Off,
automatic playback stops at the end; manual navigation still wraps. Modes are
restored after restart and default to Off in older files. See the
[shuffle research and behavior](docs/repeat-shuffle.md) for details and tests.

Open **Now Playing → ⋯ → Sleep Timer**. Drag the hours, minutes and
seconds sliders and choose **Set timer**. To cancel, choose **Turn off**.
The menu and Now Playing show the remaining time. At expiry, playback
pauses at its current position and the player stays open. Press Play
or choose a track to continue.

The countdown continues while paused, while navigating, and across track
changes. The timer belongs to the current session and starts Off after a
restart; it does not change the stored volume or playback modes.

Diagnostics default to a separate JSON file at
`$XDG_STATE_HOME/openipod/player.log` (or
`$HOME/.local/state/openipod/player.log`). Use `--log-level=debug` for more
detail, and `--log-file` to choose a development file. Linux journal setup,
retention and viewing commands are in [diagnostic logging](docs/logging.md).

## Controls

| Key | Action |
| --- | --- |
| `j` / ↓ | Move down |
| `k` / ↑ | Move up |
| Enter | Select |
| `b` / Esc | Back to Home |
| `p` / Space | Play or pause |
| ← / → | Seek backward / forward by 5 seconds |
| Shift+← / Shift+→, `h` / `n` | Previous / next track |
| `+` / `-` | Volume by 10% |
| `q` | Quit |

Open **Tracks** and choose an MP3 or FLAC from the filesystem library to play it
and view its progress in **Now Playing**. On a laptop or in QEMU, Left and
Right seek by five seconds, Shift+Left and Shift+Right switch tracks, and
`h` and `n` are aliases for previous and next. Scroll is reserved for menu
navigation. Library updates run in the background and replace the track list on
success. Volume settings persist across restarts.

## Checks

```sh
go test ./...
go test -race ./...
go vet ./...
make check
```

`make fmt` formats Go files. The Makefile expects `go` and `gofmt` in `PATH`.

## Architecture

```text
native keyboard ──> desktop input ──typed events──> App loop ──AppState──> renderer ──> window
                                                     │  ▲
                                                     │  └──player events
                                                     ├──Library.Load()
                                                     ├──Player commands
                                                     └──Storage settings
```

`internal/app` owns mutable state and chooses side effects. Adapters do not
edit it. The player composition root is `cmd/player/main.go`. See
[architecture](docs/architecture.md), [development](docs/development.md),
[testing](docs/testing.md), [diagnostic logging](docs/logging.md), and
[contributing](CONTRIBUTING.md).
