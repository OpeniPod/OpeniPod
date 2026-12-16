# Testing guide

## Manual queue

Play the first track in an album with at least three songs. In Library
tap **+** beside a song from another album twice. Open **Home → Queue**
and check that both requests precede the album's second song. Let one
song finish, then use Next. The two requests should play in order. Next
again should return to the second song in the original album. Repeat
with Favorites and Shuffle on, checking the automatic choice against
the preview before you add a request. Queue the current song from the
**…** menu. Check the page arrows on a long queue, and verify that
restarting the player clears manual requests while preserving favorites.

## Favorites

Save two non-adjacent Library songs using the row hearts. Check that the
current track stays unchanged. From Home open Favorites, play the first
song and try Next, Previous, Repeat and Shuffle. Check that unmarked songs
are skipped. Restart and check the hearts and restored playback source.
Open the **…** menu to remove a favorite, then remove the last favorite
from its row and check the empty screen. Test a long list with the page arrows.

## Artists and albums

Automated tests cover Unicode grouping, missing tags, identically titled
albums from different artists, album track ordering, paging and stable row
identities. Reducer tests check nested Back, selection after refresh, stale
click rejection, snapshot isolation and browsing without changing playback.
Playback checks exercise all Repeat/Shuffle combinations within an album,
manual navigation, empty/deleted albums and return to full-library playback.

Generate review PNGs without a native window or audio device:

```sh
OPENIPOD_BROWSE_PREVIEW_DIR=/tmp/openipod-browse-previews \
  go test ./internal/ui -run '^TestBrowsePreviewPNGs$' -count=1
```

For human acceptance, open Artists, select an artist and album, and play a
track. Confirm songs follow track numbers; Next/Previous and Repeat/Shuffle
stay within that album. Browse another album during playback and confirm the
active album does not change until a song is selected. Try the direct Albums
entry, page buttons, Back, missing tags, long Cyrillic tags, an empty library
and Update Library after removing an album. Repeat using keyboard and touch.
Restart and confirm Continue listening restores the song and position, with
full-library playback. Physical touch delivery and listening still require
the target graphical session or phone.

## Library search

Search tests cover title/artist/album matching, words across metadata fields,
case folding and canonical Unicode normalization, Cyrillic, empty queries,
missing tags, and no matches. Reducer and application tests check query editing,
character limits, snapshot isolation, refresh while searching, stale result
clicks, correct track activation, unchanged playback order, and session-only
query state. Input tests check printable shortcut keys during editing, Unicode
backspace, queued input before the next render, and native Wayland text routing.
UI tests check touch keyboard keys, query/results paging, and geometry at the
reference display size and larger default/custom-theme windows.

Generate search and keyboard PNG examples without a window or audio device:

```sh
OPENIPOD_SEARCH_PREVIEW_DIR=/tmp/openipod-search-previews \
  go test ./internal/ui -run '^TestSearchPreviews$' -count=1
```

For human acceptance, open Tracks → Search, find a Latin and a Cyrillic track
by title, artist, and album, and try a query with words from different fields.
Repeat with physical input and the EN/RU/123 touch keyboards, including digits,
punctuation, Space, Del, Clear, Done, and Back. Select a match and verify
Next/Previous still follow the full library and playback continues while
searching. Check an empty library, no matches, and a long query. Restarting must
clear the query.
Phone touch delivery and native keyboard layouts require checks in the target
graphical session; CI tests replace only the native window/device boundaries.

## Sleep timer

Sleep-timer tests advance a controlled clock instead of waiting real minutes.
They cover interval cycling, rearming, cancellation, countdown on pause,
deadline priority over track completion, repeat/shuffle, delayed start/resume
confirmations, manual continuation, shutdown cleanup, and session-only state.
UI tests check timer rows, countdowns, Settings paging and touch regions at
240×320 and larger sizes, including modern themed Now Playing.

Generate PNG previews without starting a window or an audio device:

```sh
OPENIPOD_SLEEP_PREVIEW_DIR=/tmp/openipod-sleep-previews \
  go test ./internal/ui -run '^TestSleepTimerPreviewPNGs$' -count=1
```

For human acceptance, start music, open Settings and select Sleep timer.
Check Off → 15 min → 30 min → 60 min → Off, then select 15 min and open
Now Playing. The countdown must remain visible and continue while paused and
after changing tracks. At expiry, music must pause without closing the app,
and Play must resume it. Restarting must leave the timer Off. Check the same
controls in the default theme and a custom theme. Physical suspend and phone
touch delivery require a device check; desktop tests do not establish them.

Run `go test ./...` for normal tests and `go test -race ./...` when touching
concurrency. Before a PR, run `make check`; it checks formatting, runs both test
commands, and runs `go vet ./...`.

## CI

GitHub Actions runs on every push to a branch or tag and when a pull request is
opened, reopened, or updated with new commits. It selects the Go version from
`go.mod` and runs `make all`: formatting, tests with and without the race
detector, `go vet ./...`, and a build of all packages. Results appear in the
pull request's Checks tab; step details and logs are available in the Actions
run. Use `make all` locally for the same checks and build.

## Test coverage

Reducer unit tests cover navigation bounds, volume bounds and commands, seeking
and clamping, library loading, playback events, and Back. The reducer does no
I/O, so these tests use plain values. The application integration test feeds
typed input events into a real App with FakeLibrary, FakePlayer, MemoryStorage,
and a small observing UI. It checks that selecting a track reaches FakePlayer
and returns as a rendered playing state; seek events reach the player fake.

Run manual keyboard checks on a laptop or in QEMU: Left and Right seek by five
seconds, Shift+Left and Shift+Right switch tracks, and `h` and `n` switch
tracks. Scroll events remain menu navigation.

Fakes let contributors test the application without audio files or device hardware. Add tests for observable behavior at the appropriate boundary. For event-loop changes, check cancellation, blocked sends, channel closure, and race behavior. Do not mock hardware behavior into unit tests merely to increase test count.

Filesystem library tests run on Linux in `internal/library/filesystem_test.go`.
They use temporary directories to cover recursive discovery,
extension filtering, stable IDs, ordering, empty directories, invalid roots,
persistent load, manual refresh, refresh failure, and malformed, mismatched,
or incompatible cache errors. Controlled filesystem failures and cancellation
make error tests deterministic. The permission test skips when the process can
read a directory despite its permissions, as can happen when running as root.
Application tests hold a refresh worker open to verify responsive navigation,
pause, volume changes and duplicate suppression. They check busy and completed
render snapshots, failure preserving the previous track list, stale track
clicks, and cancellation joining the worker before App.Run returns.
`cmd/player` command tests supply FakePlayer, typed App input, and a capturing
renderer. They exercise `--music-dir`, the
`~/Music` default, empty libraries, load errors, cached startup, the Settings
`Update Library` item, saved settings, and recovery from an invalid index.
Audio scan tests use small generated silence fixtures for all supported
extensions and cover text renamed to each audio extension, audio with a
different extension, MP3 tag-only files, damaged metadata, cached versus
refreshed recognition, Ogg Opus, and video-only MP4 renamed to `.m4a`.
Tagged silence fixtures cover title, artist, album and track number for MP3,
FLAC, WAV, M4A, AAC and Ogg Vorbis/Opus/FLAC, including mismatched extensions.
Existing untagged and damaged-MP3 tests also check filename fallback and keeping
recognized audio. A command test checks that ordinary startup preserves all
saved metadata and Update Library reads and saves changed tags.
Fixtures and generation commands are committed, so normal tests require no
audio tools or hardware. Full audio decoding is outside these tests.

Player tests open MP3 and native FLAC tracks from a filesystem library through
the real playback path and pull decoded samples without opening an audio
device. They check pause, resume, forward/backward seeks, boundary clamping,
and format detection with uppercase or mismatched extensions. FLAC decoder
tests compare non-silent mono/stereo PCM samples at 16 and 24 bits after partial
reads and repeated seeks, including a short final frame, an unknown sample
count, and frame format fields inherited from STREAMINFO.

Equalizer tests check the fixed presets' frequency response with synthetic
tones, exact Off bypass, independent stereo channels, stream errors and partial
buffers, bounded output, and consistent filter state across buffer sizes and
preset changes. Player control tests check live updates, pause preservation,
invalid commands, and synchronized streaming under the race detector; they do
not open an audio device. Application, storage, and command tests check Settings
navigation, preset cycling, preservation of volume, error propagation, old
settings files, and restoration of the selected preset across restarts.

For a listening check, run with a real MP3 library, start a track, then open
Settings and cycle Equalizer. Check both running and paused playback, change
tracks, and restart with the same settings file. Use a track with bass and
vocals to compare the profiles; enabled presets deliberately reserve headroom.

Automated command tests do not open an audio device or native window. Use the
listening check above to verify real output. The suite runs on the host and does
not count as a direct test of either phone.

## Native window

Repeat/shuffle checks cover all mode combinations, per-pass uniqueness across
fixed seeds, manual next/previous, empty and one-track libraries, library
refresh, and reducer snapshot isolation. App integration tests simulate track
completion through the fake player's event stream. Command and storage tests
check restoring modes together with volume and equalizer; window tests activate
Repeat/Shuffle through real scaled hit regions. See the
[research and manual playback checks](repeat-shuffle.md#verification).

`internal/desktop` tests exercise key translation, clicks, frame updates, expose,
resize and responsive layout, native driver errors, cancellation during input,
and concurrent rendering. A test driver replaces the native window, while
rendering uses the existing `ui.Display`. Command integration tests supply
FakePlayer, typed App input, and a capturing renderer to check filesystem
loading, playback requests, and saved settings without opening an audio device
or a display in CI.

For a manual check, run `go run ./cmd/player --music-dir /path/to/Music` from
an X11 desktop session or Wayland with XWayland. Navigate Home, Tracks, Now
Playing, and Settings; play, pause, resume and seek both a real MP3 and a native
FLAC; change volume and equalizer; select Update Library. While a large
folder scans, verify the Updating indicator, navigation and playback controls;
select Update Library again to verify it does not start another scan. On a
laptop or in QEMU, verify Left and Right seek by five seconds, Shift+Left and Shift+Right
switch tracks, and `h` and `n` work as
previous/next aliases. Scroll remains menu navigation. Resize and cover/uncover
the window, checking that the layout reflows and redraws without distortion.
Seek into a track, close using the window manager, and restart: Home should
show the selected Continue listening row with the saved track and position,
with no automatic playback. Press Enter or tap the row once: Now Playing
should open and playback should continue. Remove the saved file and restart
to check that the row is absent and another track can be selected. Also check
`q`, Ctrl+C, and SIGTERM shutdown. GUI smoke tests require a display and audio
device and are not part of `make check`.

Repeat the flow using the [on-screen controls](controls.md#on-screen-controls).
Load enough tracks for at least three pages at the current window size.
Page down twice, select a track, pause and resume, change volume and return Home. On **Now Playing**, check
a tap and horizontal drag along the progress bar while playing and paused;
the displayed time and progress bar should move to the chosen position.
Vertical gestures and stale gestures after a track change must not seek. After resizing the window, check the edges of a button and
the unused space beside the centered content. A drag should leave the playing
track unchanged unless it begins and ends on the seek bar.

On Linux ARM64 or x86-64 with GTK 3 installed, repeat the native-window
checks with `--platform wayland`. On outputs with different integer scales,
verify that the text and geometry remain sharp and that the same logical
controls respond to pointer input. For a Phosh session, use
`OPENIPOD_NATIVE_PANEL=1` and check that the system panel stays accessible.

## Runtime test matrix

| Target | Checks |
| --- | --- |
| Laptop | Run `make check`, then do the native-window and listening checks above. Verify keyboard navigation, X11 or XWayland, native Wayland where available, and ALSA playback. |
| Nura in QEMU (x86-64) | Build and run inside the [VM](phone.md#nura-in-qemu). Check XWayland and native Wayland where available, keyboard and mouse navigation, playback through the virtual audio device, and persistence across app restarts. Verify the on-screen controls select and play a track without a keyboard. Enable kiosk autostart, log out and back in to verify the fullscreen window, then disable autostart and verify the normal desktop returns. |
| Redmi 4X (`santoni`) and Pixel 4a (`sunfish`) | Build for ARM64 in [Nura](phone.md#build-and-launch-in-nura). Check X11/XWayland and native Wayland where available, a connected keyboard, playback on the available audio outputs, and recovery after screen lock. Record each model and Nura version tested. |

Check touch delivery on the phone. The VM uses virtual hardware. Audio
routing, physical inputs, and suspend behavior depend on the device.

## Diagnostic logging

Diagnostic tests cover lifecycle/playback records, recovery and fatal failures,
absence of error duplication, filtering, and concurrent journal priorities.
Integration checks also cover filesystem-library startup and recovery through
Update Library, plus successful, failed and cancelled refresh diagnostics
without duplicate records. On Linux with a running journald, X11 or XWayland,
and a working audio device, build the player and run
`bash scripts/check-journal.sh ./player`. The script launches the graphical
player, waits for its startup records, sends SIGTERM, and checks the graceful
stop records in the journal. See [logging](logging.md) for prerequisites and
storage configuration.

## Redmi 4X system image

Record the OpeniPod commit, Nura version, and lk2nd version. Use the same
local MP3 to check each of these on the phone:

- Cold boot and reboot open the fullscreen player directly.
- Taps select tracks and operate playback, including the progress bar and
  previous/next controls. In Phosh, verify the existing system shade and
  battery/charging display; connect and disconnect power. In the dedicated
  KWin session no app-owned bar or shade should appear.
- Physical volume keys adjust audible playback. Playback uses the lower
  speaker with headphones unplugged and routes to headphones when connected.
- Turn the screen off and wake the phone. Check that controls respond and
  playback resumes or continues as expected.
- Confirm one recovery path without a keyboard connected to the phone. Stop
  the session over USB SSH or return to lk2nd using the hardware buttons.

## Theme acceptance

Tests cover malformed and oversized JSON, catalog filtering and order,
selection and restart, fallback, artwork decoding, scaled pixels, and
shared layout/hit regions with error panels. For QEMU and the phone use
the two-design [theme acceptance checklist](themes.md#acceptance).
