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
navigation. See the status shade section for phone volume controls.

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

## Themes

Activate the Themes row in Settings to reload the JSON catalog and cycle
through installed themes and Default. The selection is saved. The layout
can move playback controls; their touch targets follow the visible buttons.
See the [local editor and installation guide](themes.md).

## Status shade

In the dedicated session without Phosh, swipe down from the top edge
or tap the app status bar to open quick controls.
Use the brightness slider to adjust the system backlight on Nura. The
volume buttons in the shade adjust the player volume. Swipe up, tap below
the controls, or use Back to close the shade.

The dedicated Nura session maps phone volume keys to the system audio output.
The on-screen volume controls and the `+` and `-` keyboard shortcuts adjust
the player volume independently. The battery indicator shows `--%` when
the system has no battery reading.

In a native Phosh session with `OPENIPOD_NATIVE_PANEL=1`, the system panel
provides status and quick controls instead of the player's shade.
