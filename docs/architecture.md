# Architecture

## Shape and dependencies

This is one Go process: a modular monolith. It keeps the first prototype easy to run and debug while allowing contributors to replace one adapter at a time. There is no internal network protocol or service deployment to coordinate.

```text
cmd/player (desktop composition root)
   ├──> internal/app
   ├──> internal/desktop
   ├──> internal/player
   ├──> internal/catalog
   ├──> internal/library
   ├──> internal/logging
   └──> internal/storage

internal/desktop ──> internal/app, internal/ui
internal/ui      ──> internal/app
internal/player  ──> internal/app, internal/music
internal/storage ──> internal/app
internal/catalog ──> internal/library, internal/music
internal/library ──> internal/music
internal/app     ──> internal/music
```

Arrows show direct Go imports. `app` uses player, library, and storage through
interfaces; `cmd/player` supplies their concrete implementations and the
desktop window.

`music` has the small `Track` type. `app` defines events, `AppState`, the reducer,
and consumer-side interfaces. `desktop` converts keyboard, pointer, and
window-close events into App events. `ui` renders a state snapshot using an embedded font and supplies the
control rectangles. The reference layout is 240×320. On taller screens,
the canvas reflows content and anchors the transport and volume controls
near the bottom.
`library` supplies filesystem and fake adapters; `player` supplies real and
fake players; `storage` supplies file and memory adapters. `cmd/player` is the
player entry point and wires the window with the real player and filesystem
library. The application core imports no window-system or audio package.

`internal/desktop` implements both `app.Input` and `app.Renderer`. The
adapter retains an immutable render snapshot and control rectangles. It
maps input through the same logical canvas used to draw the UI. Repainting
reuses the frame, and resizing reflows the layout from the latest snapshot.

Shiny supplies the X11 window backend. On Linux ARM64 and x86-64 the Wayland
backend uses GTK 3, loaded at runtime. The native Phosh session uses Wayland
when available. GTK reports the window size in logical units and its output
scale. OpeniPod rasterizes the layout and embedded fonts at the buffer's pixel size.
Touch and pointer events use logical coordinates. Wide layouts keep the main content centered.

## State and event flow

The `App` event loop is the sole owner of mutable `AppState`. The reducer computes a new state and small commands; it performs no I/O. The loop executes commands and renders a copy of the state. Adapters never mutate state, and UI never calls Player or Library.

```text
keyboard or pointer → window backend → App → Reduce → state + command
                                              │
                                              └→ Player.Play(track)
                                                     ↓
                                               PlaybackStarted event
                                                     ↓
                                               App → Reduce → Render(state)
```

Events are Go types, not string tags. `SelectPressed` on a track requests
`Play`; the player emits `PlaybackStarted`; only that event marks playback
as playing. The real player includes the decoded duration in `PlaybackStarted`.
Library and settings are loaded at startup through their
interfaces. The Settings screen exposes Update Library, Volume
and Themes as selectable items. Now Playing exposes `RepeatPressed` and
`ShufflePressed`; the reducer resolves them against current settings and
ignores them on other screens. Selecting `Update Library` sets
`Library.Refreshing` and starts one App-owned worker for `Library.Refresh`.
The worker sends its result to the event loop, which clears the busy status
and replaces the track list only after success. While scanning, the loop
continues handling navigation, playback, and settings; duplicate requests
are ignored. Track activation includes the rendered track ID so a click
cannot select a different track after the list changes. A load or refresh
failure becomes visible in state; a refresh failure preserves the existing
in-memory list and saved index. App logs
recoverable error events and reports fatal failures once at the Run boundary,
with component and operation context. Main preserves the failing exit status
without logging the same error again.

The optional catalog adapter receives a query only on an explicit online
search. The app runs one catalog operation at a time on a cancellable worker.
It discards late results after a return to local search. Download requests
identify a displayed recording. The adapter verifies its metadata again
and checks the temporary file for MP3 frames before publishing it without
replacing existing files. Success triggers the regular library refresh.
Only the local library supplies playable tracks.

The Tracks screen keeps a bounded window of decoded thumbnails in
`LibraryState`. App loads missing artwork on a cancellable worker and publishes
`TrackArtworkLoaded` events; rendering and pointer handling perform no file I/O.
Its bottom mini-player remains fixed while the list scrolls, and activating its
metadata opens Now Playing without changing the current track. Keyboard
navigation keeps the selected row moving within the visible list until it
reaches an edge, then scrolls the rows inside the fixed list area.
Pointer scrolling uses `TrackListScrolled` or `TrackListScrolledTo`, separate
from keyboard selection. The reducer clamps the viewport and keeps its selected
row visible without playing it. The scrollbar shares thumb geometry between
rendering and hit testing; a drag retains its grab point across renders and is
cancelled if the viewport geometry or library size changes. Mini-player and
header controls stay outside the scrolling region.

`internal/logging` configures JSON file output or priority-prefixed journal
streams. `cmd/player` passes its `slog.Logger` through `app.WithLogger`; App
does not know about Linux journal configuration or files. Logging performs no
state mutations, and the reducer remains pure. See [logging](logging.md).

The Now Playing options menu exposes the fixed Off, Bass boost, and Vocal
presets. The reducer validates the selected preset. App sends the selected preset through `Player.SetEqualizer` and the
existing settings-save command. The preset lives in `SettingsState`; UI only
renders it. Startup applies the saved preset before playback. Older files
default to Off and unknown values are normalized to Off.

The real player filters the resampled 48 kHz stereo stream before `beep.Ctrl`
and volume. Off is an exact bypass. Bass boost uses a +6 dB low shelf at 150 Hz;
Vocal uses a +4 dB peaking filter at 2 kHz with Q 0.8. Biquad coefficients follow
the [W3C Audio EQ Cookbook](https://www.w3.org/TR/audio-eq-cookbook/).
Input attenuation compensates each preset's maximum gain; enabled profiles
bound output samples to `[-1, 1]`. Each channel has independent filter history.
Each new track gets a fresh filter; a preset change resets filter history while
retaining source position and pause state. The player takes its mutex and then
the speaker lock when updating the active filter, following the existing audio
lock order. Audio callbacks do not acquire the player mutex.

The real player selects MP3 or native FLAC decoding from the file signature.
Both feed the same resampling, equalizer, pause and volume chain. The FLAC
adapter uses `github.com/mewkiz/flac` to decode frames and owns its sample
buffer. Playback records frame offsets as it goes. Seeking scans only as far
as the target and locates the exact sample within its frame. If STREAMINFO
omits the sample count, opening the track scans the frames to determine its
duration.

Home and track-list movement **clamps** at the first and last item. Next and
previous track commands wrap around the active playback source (the loaded
library, Favorites or selected album). Volume clamps to 0..100. Back follows the
artist/album hierarchy, returns from Now Playing to the screen that opened it,
and otherwise returns to Home while preserving track selection and scroll
position. Home shows Library, Artists, Albums, Favorites, Queue and Settings as rows
under the existing Now Playing hero. The rows scroll on short screens and can
be reached by keyboard, mouse wheel, scrollbar or vertical swipe. Tracks,
Settings, Favorites and Queue share the compact mini-player. Volume touch controls
live in the Settings row, with no second transport or volume strip at the
bottom.

`PlaybackSource` identifies the collection independently of the visible
screen. `TrackLikeChanged` updates saved track IDs without changing playback.
`LikedTracks` filters the current library in library order. Missing files
stay in the saved ID set so they can return after a library refresh. The
reducer and storage adapters clone slices to keep earlier snapshots immutable.

`TrackQueued` appends a valid library ID to the session's manual queue.
The first request saves the current automatic track as an anchor. Playing
requests preserves the source and shuffled order. The reducer skips IDs
already played by request for the rest of that pass. Refresh removes
unavailable requests. `QueueEntries` runs the automatic selection logic
on a value copy to show forthcoming songs without consuming the queue,
changing the current selection or advancing the shuffle generator.

Repeat and shuffle decisions remain in the reducer. App chooses a session seed;
the state holds it, a generation counter and an immutable-by-convention shuffled
ID slice. Each new order uses a local PCG source and Fisher–Yates, so Reduce
remains deterministic and has no shared RNG or I/O. Rendering receives a copy
of the ID slice. Only the modes are saved through Storage, not the session
order. `TrackFinished` advances or stops according to repeat mode; automatic
advancement preserves the current screen. Manual Next/Previous ignore Repeat
One and follow the current order. See [repeat/shuffle](repeat-shuffle.md) for
pass boundaries, refresh behavior, research and reproducible checks.

## Artist and album browsing

App owns the session-only `BrowseState`, including sorted artist and album
catalogs and the selected album's ordered tracks. Group keys use trimmed,
NFC-normalized, case-folded tags; albums are keyed by both track artist and
album title. Empty keys stay distinct from literal fallback label text.
The current model has track numbers but no disc or album-artist field.
Numbered tracks sort first, then unnumbered tracks, with path and ID tie
breaks. Library order, IDs, persisted index and settings formats are unchanged.

`BrowseItemActivated` carries the rendered screen, absolute index and group
or track identity. The reducer rejects stale clicks, owns hierarchical Back
navigation, and rebuilds catalogs after successful library refreshes, retaining
selected identities when possible. A deleted artist/album returns browsing to
a valid parent. Failed refreshes preserve the catalogs. Render snapshots copy
all browse slices; UI renders rows and emits events without reading files.

Selecting an album track sets a separate session playback album key. Existing
repeat/shuffle helpers consume `playbackTracks`, which resolves that key from
the loaded library in album order, independently of the visible browsing list.
Only explicit track selection changes the playback source. Choosing a track
from Tracks restores the full library. Refreshing re-resolves the active album;
if it disappears, advancement stops rather than falling back to other albums.
The last-track checkpoint format remains unchanged: restart restores the track
and position in full-library mode, without persisting the album scope.

## Concurrency and shutdown

Library search is a session-only `ScreenSearch` and `SearchState` owned by App.
It filters the already loaded tracks by normalized, Unicode-case-folded query
words across title, artist, and album. Results are a separate slice in library
order; the source library and playback order remain unchanged. Editing resets
selection to the first match; a library refresh recomputes results and preserves
the selected ID when it still matches. Result activation carries both its
visible index and track ID, rejecting stale clicks after a refresh or edit.
Render snapshots copy the results slice.

Window adapters provide text with an optional normal keyboard shortcut. The
reducer chooses between text and shortcuts from the sequential application
state, avoiding races with an older rendered focus snapshot. App also resolves
the Quit shortcut before its input-loop exit check. The graphical keyboard
emits the same typed input events as physical typing; it owns no library or
playback decisions. Native Wayland converts key symbols through GDK's Unicode
conversion and queues input without dropping full-buffer keystrokes.

The sleep timer is session state in `AppState`, separate from `SettingsState`.
The reducer holds the Now Playing editor draft until confirmation. App supplies timestamps and
owns a stoppable wakeup in its existing event loop. While active, the wakeup
updates the displayed countdown once per second, independently of playback
events. Deadline checks also run before incoming events so a queued
`TrackFinished` cannot start another track after expiry. Expiry disables the
timer and requests `Player.Pause` once for active playback. An in-flight start
is paused when confirmed; automatic completion stays suppressed until an
explicit playback action. The UI renders the draft and emits typed timer events. Cancelling, replacing, and shutting down stop the wakeup;
no additional worker goroutine or storage format is introduced.

The native window event worker sends input events to a buffered channel. The
App loop selects input events, player events, refresh results and context
cancellation, then
changes state sequentially. On exit it cancels and waits for the window event
worker and any in-flight library refresh, then calls `Player.Close` on every
exit path. Input EOF drains pending refresh results; explicit quit or context
cancellation cancels the worker. The real player stops speaker output,
closes the active decoder, and waits for any completion callback worker. The
fake player implements `Close` as a no-op. No mutex protects AppState because
it has one owner.

The window event worker also handles resize, expose, and close events. App
calls `Render` in its own loop. An adapter-local mutex serializes drawing,
buffer replacement, and repainting; it does not protect application state.
Context cancellation wakes the native event queue so a blocked input worker
can exit. The window and display font resources are released only after
`App.Run` has stopped its input worker and closed the player. Window close
sends `QuitRequested`, allowing App to flush pending settings before exit.
Renderers may implement `FrameAnimator` to request 30 Hz redraws while visual
transitions or playback-following animations are active; ordinary rendering
remains event-driven. On an animation tick, an optional `AnimationRenderer`
can advance its last immutable snapshot without copying the library or
rebuilding touch targets. The desktop window repaints only the animated
artwork when it owns a clear region. Overlays, text scrolling, free layouts
and track transitions use a full repaint. GTK can coalesce animation frames
while the previous one is awaiting presentation. Input and state changes
always replace the whole frame. Decoded source images are shared read-only.
Each display owns its tinted images, scaled layers and animation state.
Playback start and resume wait for the visible tonearm transition to finish,
so audio starts after stylus contact. Pause stops audio immediately while the
tonearm lifts off.

The player opens the default ALSA playback device through its output adapter.
If opening fails, it emits an output error and retries on the next track
selection or resume of a restored paused track. The library and settings stay available. One player-owned worker
writes samples and closes the device. The player's audio mutex protects the
mixer and the active effects while that worker reads them. ALSA writes happen
outside the mutex so that the worker can stop without blocking controls.
If an active output fails, the worker stops pulling samples while it reopens
the device. The track and pause state stay in place. The worker retries any
unaccepted frames before pulling more, unless the user changes tracks or seeks.
Audio already queued in the disconnected device may be lost.

The App loop also handles a settings-save timer. Settings writes run
synchronously in that loop; storage starts no worker goroutine. After settings
have loaded successfully, orderly exits through quit, input EOF, cancellation,
or an error flush pending changes. The flush uses a fresh context independent
of cancellation, with a two-second timeout. Save errors are returned alongside
any existing application error. The entry point handles both interrupt and
SIGTERM; abrupt termination or power loss can lose pending changes.

## Adapters and future phone integration

`FakeLibrary` supplies stable sample tracks. `FakePlayer` records the current
track and reports playback events without audio. `Memory` stores settings only
until process exit and remains available for tests. These make UI and
application work possible without music files or a device.

`File` implements the same Storage interface and is used by `cmd/player`.
It stores the complete `SettingsState` as compact JSON. The default path is
`openipod/settings.json` under `os.UserConfigDir()`; `--settings-file` overrides
it. A missing file uses default settings, including volume 50%; invalid JSON
or a read error prevents startup. Missing fields retain their default values.
Saving creates parent directories, writes and syncs a temporary file in the
same directory, then renames it over the destination.

App owns the save schedule: each settings change restarts a 500 ms timer, so
rapid changes are combined into one write after changes stop. Returning to the
last saved values cancels the pending write. Navigation and rendering do not
save settings. The reducer emits a save command; App schedules it and calls
Storage when the timer fires or pending changes need flushing on shutdown.

The settings file also stores the last confirmed track ID and position
(`last_track_id` and `last_position_ns`). Position events are tagged with
the track ID so late progress from another track cannot overwrite the saved
position. Progress changes schedule a five-second checkpoint without
restarting that timer on each event. Settings controls retain the 500 ms
debounce. After library load, App looks up the saved ID and asks Player to
prepare the decoder at a clamped position in the paused state. The adapter
returns the actual decoded track and position without starting playback.
Home selects Continue listening after successful restoration. The reducer
and UI share its availability predicate: a paused, confirmed saved track
still present in the library. One activation resumes the prepared decoder
and opens Now Playing. An unavailable track clears the saved record and reports a recoverable error;
a subsequent user selection can play normally.

`Filesystem` implements the same Library interface and is selected by
`--music-dir`. It stores a versioned, root-specific index at
`<cleaned-absolute-music-root>/.openipod-library.json`. A missing index causes
the first `Load` to scan recursively and atomically save the result; subsequent
loads read the index only, without walking the directory or statting tracks.
`Refresh` performs that scan and atomic replacement synchronously. It filters
regular files by extension, then recognizes audio from their contents in
`internal/library`. MP3 and AAC/ADTS require two consecutive frames; FLAC,
RIFF/WAVE, and Ogg require mandatory audio headers. MP4/M4A requires an audio
handler and media data, using selective box parsing with
`github.com/abema/go-mp4`. MP3 framing uses `github.com/tcolgate/mp3`.
After recognition, the same scan reads song tags and duration into the existing
`music.Track`. ID3 parsing uses `github.com/dhowden/tag`; Vorbis comments,
RIFF INFO/embedded ID3, and MP4 iTunes fields are read in `internal/library`.
Tag errors are diagnostic warnings rather than evidence of non-audio content.
Missing/blank titles fall back to the filename; other missing fields and unknown
duration use zero values. Duration uses headers or frame counts without sample
decoding. Full audio integrity is not checked. Unrecognized files are skipped with a
diagnostic warning containing the path and reason. It returns tracks sorted by
path. Track IDs are
SHA-256 hashes of cleaned absolute paths. Scans observe context cancellation
and return no partial list after a read or save error. Malformed, mismatched,
or incompatible indexes are errors rather than reasons to rescan. It owns no
application state, starts no goroutines, and uses no filesystem watcher. The
App controls when the explicit refresh runs in a worker. The desktop player
defaults to the filesystem library at `~/Music`.

Use a keyboard or pointer on a Linux laptop or in QEMU during development. The
physical test targets are the Redmi 4X (`santoni`) and Google Pixel 4a
(`sunfish`) running Nura. See the [Nura guide](phone.md) for launch
requirements and the [test plan](testing.md#runtime-test-matrix) for device
checks. Phone sessions that deliver taps as pointer clicks use the same
window adapter. A future adapter for physical phone buttons can emit typed
events at the `app.Input` boundary.

The system shell owns battery and charging indication, brightness and
quick settings. OpeniPod draws no imitation system panel and reserves no
touch regions for it. In Phosh, native Wayland maximization leaves the
system work area and gestures to Phosh. Dedicated sessions without a system
panel do not display a battery indicator in OpeniPod.

## Themes

The pure `internal/theme` package validates versioned JSON and loads a sorted
catalog. The composition root supplies the catalog loader to App. The App
event loop owns the selected ID and publishes immutable theme snapshots;
Storage persists only the ID. The UI derives rendering and hit regions from
the same logical layout and rasterizes text at the backend's pixel scale.
The player's catalog includes an embedded Cassette theme before imported
JSON themes. It keeps the classic vinyl layout and controls with a purple
grain background and an embedded portable-player frame around the animated
cassette. The frame and tape PNGs decode once and are shared read-only. Its reserved
ID `builtin/cassette` cannot collide with a theme filename; no extra settings
fields or color presets are introduced. Back is visible on every inner
screen; Repeat and Shuffle remain interactive even in a legacy theme with
`show_modes: false`.
Embedded JPEG/PNG cover art is decoded and bounded by the library adapter
when App selects a new track in a cover theme. UI reads no audio files.
The loopback-only browser editor calls the same renderer with sample state
and never receives filesystem paths from the browser.
Version 1 uses the built-in layout rules. Version 2 stores individual
Now Playing elements as fractions of their available movement along each
axis. The editor reads actual element bounds from `/layout`. The renderer
and hit testing apply the same placement rules to each phone's canvas.
Controls can cover artwork. If two controls collide, the last moved takes
priority and the editor shows the adjustment.
