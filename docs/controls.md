# Controls

## On-screen controls

Home shows **Continue listening** when the saved track has been restored in
pause. It is selected at startup; Enter or one tap resumes playback at the
saved position and opens Now Playing. The row disappears when no paused,
available saved track exists.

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
| `b` or Escape | Return to Home |
| `p` or Space | Play or pause |
| Left / Right Arrow | Seek backward / forward by five seconds |
| Shift+Left / Shift+Right | Play the previous / next track |
| `h` / `n` | Play the previous / next track |
| `+` / `=` or keypad `+` | Increase player volume by 10% |
| `-` or keypad `-` | Decrease player volume by 10% |
| `q` or Ctrl+C | Quit |

The player's volume is saved between runs. Scroll input is reserved for menu
navigation. See the system controls section for phone volume controls.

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

## Library search

Open Tracks and activate **Search** or press `/`. The query field accepts
physical keyboard input and the on-screen EN/RU keyboard. Use **123** for
numbers and punctuation, **Space** for a word boundary, **Del** or Backspace
to delete the last character, and **Clear** to reset the query.

The match count updates during editing. On a small display the touch keyboard
occupies the results area; activate **Done** or press Enter to hide it and
browse matches. On a taller display, available space above the keyboard also
shows results. Use the existing UP/DOWN page controls or arrow keys to navigate;
tap a result or press Enter when editing has finished to play it. Tap the query
field to reopen the keyboard. Back/Escape returns to Tracks.

Search matches all query words across title, artist, and album, irrespective of
case, including Cyrillic and canonically equivalent Unicode text. Empty queries
show the complete library; unmatched queries show No matches. Query text is
session-only. Selecting a result preserves the full-library playback order and
existing Repeat/Shuffle modes.

While the query field is active, printable shortcut keys, including `q`, `j`,
`k`, Space, and `+`/`-`, insert text. Up/Down move to results, Enter finishes
editing, and Ctrl+C quits. On-screen playback controls return when the touch
keyboard is hidden; physical volume keys retain their system-volume function.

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
