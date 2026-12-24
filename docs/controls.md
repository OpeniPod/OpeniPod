# Controls

## On-screen controls

Home shows the current track beside the theme's vinyl or cassette artwork,
with progress and previous/play-pause/next controls. Tap its artwork or
metadata to open Now Playing; if the saved track was restored in pause,
this resumes it.
With no selected track, Play starts the library's first track (or a shuffled
track when Shuffle is enabled). Home offers **Library** (the Tracks list),
**Artists**, **Albums**, **Favorites**, **Queue**, and
**Settings**. On a short display, drag the scrollbar on the right, use the
mouse wheel/trackpad, or swipe vertically over the visible Home rows. These
actions scroll the viewport; tapping a row opens it. Tall displays show more
rows at once. Home has no duplicate mini-player at the bottom.

Tap the heart on a Library row to save or remove that song without starting
playback. In Now Playing, tap **… → Add to Favorites** or **Remove from
Favorites**. Home shows the number of available favorites. Select a song in
**Favorites** to keep automatic playback, Next, Previous, Shuffle and Repeat
inside that collection. Use the page arrows for a long list. Selecting a
track in Library or Search returns to library playback. Selecting an album
track starts that album's order.

Tap **+** beside any song in Library or **… → Add to Queue** in Now
Playing. Adding a song leaves the current song playing. On **Home → Queue**,
the manual requests appear first, followed by up to ten automatic choices.
Swipe to page through long lists. A song can only be queued once until it
starts playing. Next and the end of a track play requests in order. After
the last request the player continues the original album, Favorites or
library order. You can queue songs outside that collection. Closing the
player clears the manual queue.

In **Tracks**, drag the scrollbar on the right, use the mouse wheel/trackpad,
or swipe vertically over the list. Scrolling moves the viewport without
starting playback; tap a visible track to play it. The number of rows depends
on the window height. Back returns to the parent list or Home, preserving list
position. Tracks, Settings and Favorites share a compact mini-player with
artwork and previous/play-pause/next icons. Tap its metadata to open Now
Playing. In Settings, the **−** and **+** buttons beside Volume adjust it by
10 percentage points. On **Home** and **Now Playing**,
tap the progress bar to seek directly to a position, or drag horizontally
along it and release. Previous, play/pause and next use icon controls.
The five-second seek shortcuts remain available on a keyboard.
**Now Playing** has tappable Repeat and Shuffle icons beneath the transport
controls, including when no track is selected. Inactive icons are muted,
and enabled icons use the theme accent. Repeat cycles Off → All → One → Off.
One adds a **1** inside the repeat arrows. Shuffle toggles Off/On.

A click activates a control when the primary button is released on it.
Dragging across ordinary buttons cancels the action; a horizontal progress-bar gesture seeks on release. A touchscreen can use these
controls if the graphical session delivers taps as primary pointer clicks.
Use the [Nura guide](phone.md) to set up a test session.

## Keyboard

Focus the player window to use these keys on a laptop, in QEMU, or with
a keyboard connected to a phone.

| Key | Action |
| --- | --- |
| `j` or Down Arrow | Move down one item |
| `k` or Up Arrow | Move up one item |
| Enter or keypad Enter | Select the current item |
| `b` or Escape | Return to the parent list or Home |
| `p` or Space | Play or pause |
| `r` / `s` | Cycle Repeat / toggle Shuffle on Now Playing |
| Left / Right Arrow | Seek backward / forward by five seconds |
| Shift+Left / Shift+Right | Play the previous / next track |
| `h` / `n` | Play the previous / next track |
| `+` / `=` or keypad `+` | Increase player volume by 10% |
| `-` or keypad `-` | Decrease player volume by 10% |
| `q` or Ctrl+C | Quit |

The player's volume is saved between runs. Arrow keys move the selected row;
wheel, scrollbar and swipe input scroll the list viewport. See the system
controls section for phone volume controls.

## Artists and albums

Open **Artists → artist → album → track**, or **Albums → album → track**.
Use `j`/`k`, arrow keys and Enter, or tap rows. Lists have UP/DOWN page buttons.
Artist rows show album and track counts; album rows include the artist name.
Missing tags use Unknown artist/Unknown album groups. Album songs follow track
numbers; unnumbered songs follow numbered songs, with paths breaking ties.
Albums with the same title from different track artists are separate groups.

Back/Escape returns from album tracks to albums, then to Artists if entered
through an artist, otherwise Home. Back from Now Playing returns to the album
list of songs when that album is still the browsing context. Opening Now
Playing directly from Home keeps its normal Back-to-Home behavior.

Selecting an album song confines Next/Previous, natural advancement, Repeat,
and Shuffle to that album. Repeat Off stops at its end; manual Next/Previous
wrap within the album. Merely opening another artist or album does not change
playback. Selecting a song from Tracks restores full-library playback.
The album playback scope is session-only; Continue listening after restart
restores the saved song and position using the full library.

## Playback settings

In Settings, use the row controls or `j`/`k` and Enter. Update Library starts
a background scan and displays Updating until it finishes. Navigation and
playback controls remain usable; repeated update requests are ignored.
Volume increases by 10 with Enter; its row's minus/plus controls adjust it
in either direction. Repeat and Shuffle are controlled on Now Playing,
not in Settings. All modes are saved between runs.
Repeat One applies to automatic completion, not manual Next/Previous. Manual
navigation wraps in the current library/shuffled order. See
[repeat and shuffle](repeat-shuffle.md) for the full behavior.

## Sleep timer

Open **⋯** next to the track name in **Now Playing**, then choose **Sleep Timer**. Drag the
Hours, Minutes, and Seconds sliders and tap **Set timer** to start or replace
the countdown. **Turn off** cancels the timer. Back closes the editor and
discards its draft. The active countdown appears at the bottom of Now Playing
and in the menu. Choose **Equalizer**
in that same menu to select Off, Bass boost, or Vocal.

The countdown continues during pause and track changes. At expiry the current
track pauses, keeping its position, and the timer switches Off. If playback is
already stopped or paused, it stays that way. Repeat and Shuffle do not override
the sleep pause; Play or a new track selection resumes normal playback.
The application stays open. The timer is not saved and is Off on the next launch.

## Themes

Activate the Themes row in Settings to reload the JSON catalog and cycle
through installed themes and Default. The selection is saved. The layout
can move playback controls; their touch targets follow the visible buttons.
See the [local editor and installation guide](themes.md).

## Library search

Open Tracks and activate **Search** or press `/`. The query field accepts
physical keyboard input and the on-screen EN/RU/123 keyboard. Use **123** for
numbers and punctuation, **Space** for a word boundary, **Del** or Backspace
to delete the last character, and **Clear** to reset the query.

The match count updates during editing. On the reference display, one match
stays visible above the touch keyboard; on taller displays, more results fit.
Activate **Done** or press Enter to hide the keyboard and browse matches. Use
the UP/DOWN page controls or arrow keys to navigate; tap a result or press
Enter when editing has finished to play it. Tap the query field to reopen the
keyboard. Back/Escape returns to Tracks.

Search matches all query words across title, artist, and album, irrespective of
case, including Cyrillic and canonically equivalent Unicode text. Empty queries
show the complete library; unmatched queries show No matches. Query text is
session-only. Selecting a result preserves the full-library playback order and
existing Repeat/Shuffle modes.

While the query field is active, printable shortcut keys, including `q`, `j`,
`k`, Space, and `+`/`-`, insert text. Up/Down move to results, Enter finishes
editing, and Ctrl+C quits. On-screen playback controls return when the touch
keyboard is hidden; physical volume keys retain their system-volume function.

## Online search

Open **Tracks → Search**, type a title or artist such as `piano`, then tap
**ONLINE** to finish typing and search in one tap. **DONE** just closes the
keyboard. Typing searches local files. Only tapping **ONLINE** sends the
query to Internet Archive. If it returns no matches or fails to respond within
eight seconds, OpeniPod also searches Deezer for metadata only. Type artist and title together in either order.
Spaces and dashes separate words. Each word can match either the title
or the artist. Results include recordings regardless of license.
**Info only** identifies entries without a downloadable single CC0 MP3.
The catalog is limited and may have no matches for a given song.
No account or API key is needed.

Tap **Download** next to a result, or select it with the arrow keys and press
Enter. OpeniPod saves the file to the configured music folder and refreshes
the library. Tap **LOCAL** to see local matches, or go back to Tracks to find
the file if its embedded tags differ from the catalog listing.

On Nura with the [dedicated Phosh profile](phosh-player.md), swipe down
and turn on **Wi-Fi**. Open **Settings → Wi-Fi** in the player, choose a
network and enter the password in the system prompt. NetworkManager stores
the profile and reconnects to saved networks according to system policy.
Tap **Back to OpeniPod** when connected.

## System controls

OpeniPod does not draw a status bar, battery indicator or quick-settings
shade in any mode. In Phosh, swipe down from the system top edge to use
the existing Phosh panel, including its battery and charging indication
and brightness controls. OpeniPod does not intercept that system gesture.

The dedicated Nura session maps phone volume keys to the system audio output
when system controls are enabled. The on-screen volume buttons and the
`+` and `-` keyboard shortcuts adjust player volume independently.
In the native Phosh session, system volume keys and brightness are handled
by the shell. A session without a system panel does not display a battery
indicator in OpeniPod.
