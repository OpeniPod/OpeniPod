# Controls

## On-screen controls

Home shows **Continue listening** when the saved track has been restored in
pause. It is selected at startup; Enter or one tap resumes playback at the
saved position and opens Now Playing. The row disappears when no paused,
available saved track exists.

Home also offers **Artists** and **Albums**. Use **UP/DOWN** to reach menu
items on another page.

Click a menu item to open it or a track to play it. In **Tracks**, **UP** and
**DOWN** move between pages of tracks; the number of rows depends on the
window height. **BACK** returns to Home.
**PREV**, **PLAY/PAUSE**, and **NEXT** control playback. The **−** and **+**
buttons change the player's volume by 10 percentage points. In **Now Playing**,
tap the progress bar to seek directly to a position, or drag horizontally
along it and release. Previous, play/pause and next use icon controls.
The five-second seek shortcuts remain available on a keyboard.
**Now Playing** also shows the current Repeat (Off/All/One) and Shuffle
(Off/On) modes next to the playback status, including when no track is
selected. These indicators are read-only; change the modes in Settings.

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
| Left / Right Arrow | Seek backward / forward by five seconds |
| Shift+Left / Shift+Right | Play the previous / next track |
| `h` / `n` | Play the previous / next track |
| `+` / `=` or keypad `+` | Increase player volume by 10% |
| `-` or keypad `-` | Decrease player volume by 10% |
| `q` or Ctrl+C | Quit |

The player's volume is saved between runs. Scroll input is reserved for menu
navigation. See the system controls section for phone volume controls.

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
Volume increases by 10 with Enter; the global minus/plus controls adjust it
in either direction. Repeat cycles
Off → All → One → Off; Shuffle toggles Off/On. All modes are saved between runs.
Repeat One applies to automatic completion, not manual Next/Previous. Manual
navigation wraps in the current library/shuffled order. See
[repeat and shuffle](repeat-shuffle.md) for the full behavior.

## Sleep timer

Activate **Sleep timer** in Settings with Enter or a tap to cycle
**Off → 15 min → 30 min → 60 min → Off**. Selecting an interval starts it
immediately, replacing any previous deadline. Off cancels the countdown.
Settings displays the chosen interval and remaining `MM:SS`; Now Playing shows
`Sleep MM:SS` while active. Use the Settings page controls on a small window
to reach rows outside the visible page, or navigate with `j`/`k`.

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
