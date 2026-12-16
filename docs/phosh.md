# Optional OpeniPod autostart inside Phosh

For a lock screen, player and limited shade with no app launcher, use the
[dedicated Phosh profile](phosh-player.md). Choose a single startup method.

This is an **opt-in, user-level** way to run OpeniPod in an existing Phosh
session on Nura. It is not the dedicated OpeniPod/KWin boot session. It does
not install, configure, stop, replace or imitate the system Phosh status bar,
quick-settings shade, lock screen or compositor.

The Redmi 4X user has approved **keeping the normal Phosh pull-down panel**.
OpeniPod no longer draws an alternative status bar or shade in any mode.
Do not replace Phosh's panel or change its gestures for this integration.

## Requirements

- A working **Phosh Wayland user session**, with GTK 3 available for the player.
- An executable OpeniPod build installed at `/usr/bin/openipod`, or an
  explicitly chosen executable file somewhere accessible to the Phosh user.
- A writable `$HOME` and user XDG autostart directory.
- The current user's music library at `$HOME/Music` and custom themes at
  `$HOME/Themes` (created/populated by the user; the installer does not create,
  import or modify either).

These helpers do **not** require root, SSH, a flashed image or system packages
changes. They make no changes to the existing dedicated KWin session or its
systemd services. They do not start a graphical session themselves.

## Enable autostart

Run in the source checkout as the **regular Phosh user**, not as root:

```sh
# Use the player already installed by the Nura package:
sh scripts/install-phosh-autostart.sh

# Or explicitly supply a previously built executable instead:
sh scripts/install-phosh-autostart.sh /path/to/openipod
```

If you installed the Nura APK rather than copying the repository, use the
same helpers shipped under `/usr/libexec/openipod/`:

```sh
sh /usr/libexec/openipod/install-phosh-autostart.sh
sh /usr/libexec/openipod/remove-phosh-autostart.sh
```

The selected executable must already exist and be executable. The install
helper does not copy, replace or update the player binary. It copies only its
small launcher to `~/.local/bin/openipod-phosh-launch` and creates
`$XDG_CONFIG_HOME/autostart/openipod-phosh.desktop` (default:
`~/.config/autostart/openipod-phosh.desktop`). That entry uses
`OnlyShowIn=Phosh;`, so a desktop that honors XDG autostart will launch it
**only in Phosh**, at the next normal Phosh login.

The launcher executes the player with the proven phone configuration:

```sh
OPENIPOD_NATIVE_PANEL=1 OPENIPOD_SYSTEM_CONTROLS=0 GDK_BACKEND=wayland \
  /usr/bin/openipod --platform wayland --music-dir "$HOME/Music" --scale 1
```

If a custom executable was provided, its absolute path is used in place of
`/usr/bin/openipod`. The launcher requires a native Wayland session and never
falls back to X11 or starts an alternate compositor. GTK maximizes OpeniPod
**within the Phosh work area**, leaving the system status/quick-controls panel
visible and available. Phosh, not OpeniPod, owns its battery/charging display.

Installation is idempotent when repeated with the **same binary path**. The
helper refuses to overwrite a modified launcher or a different `.desktop`
entry, and refuses symlinked destination paths. It also checks for another
active user OpeniPod autostart (including the older kiosk launcher) and aborts
rather than creating competing player windows. Do not ignore a conflict or
remove another entry blindly: inspect how the existing session is launched.
A disabled autostart (`Hidden=true` or `X-GNOME-Autostart-enabled=false`) is
not a running conflict. To switch the configured binary path, disable this
entry explicitly and install again.

For one manual launch in an **already running Phosh session**, without
installing autostart, use:

```sh
sh scripts/openipod-phosh-launch.sh /usr/bin/openipod
```

Do not start a second copy if OpeniPod is already running. A manually started
instance exits with its ordinary window/session. The helper does not change
the system default session or restart Phosh.

## Disable and remove autostart safely

```sh
sh scripts/remove-phosh-autostart.sh
```

The remove helper only deletes its recognized, marked
`openipod-phosh.desktop` entry. It refuses to delete an unrelated user file or
symlink, and may be run repeatedly. It intentionally keeps the executable,
installed launcher, music library, themes and settings. You can log out and
back into Phosh to confirm OpeniPod no longer starts automatically. The system
Phosh panel continues to behave exactly as before.

The following data are never modified by these helpers:

- `$HOME/Music` and the music library/cache files
- `$HOME/Themes`, plus user settings, bookmarks or state in XDG directories
- Existing Phosh panel, compositor, systemd services, lock screen and image

Do not use the older `install-nura-kiosk.sh` / `remove-nura-kiosk.sh` to manage
this entry; those are separate **X11/XWayland kiosk** helpers.

## Test and acceptance

The host-only, non-destructive shell checks use a temporary home and a mock
player (no phone, compositor, root or audio device required):

```sh
sh scripts/test-phosh-autostart.sh
```

They test launcher environment and flags, custom executable paths with spaces
and percent signs, Phosh-only autostart, idempotent install/remove, conflict
detection, symlink protection, and unchanged mock `$HOME/Music`, `$HOME/Themes`
and settings data. Unusual Exec paths containing quotes, backslashes, dollar
signs, backticks or newlines are rejected rather than ambiguously escaped.

For eventual physical acceptance on an unlocked test device, record the Nura
version, OpeniPod commit and phone model, then:

1. Start a normal Phosh session and confirm its usual top status bar and
   pull-down shade are available **before** launching the player.
2. Enable this optional user autostart, log out/in, and confirm OpeniPod opens
   within the Phosh work area. From the top edge, open and close **Phosh's own**
   shade; no OpeniPod shade should replace it.
3. Browse music, pause/play a track, then dismiss/reopen the shade. Confirm the
   existing system controls and lock screen still work.
4. Observe the **actual phone** battery percentage, charging state and the
   response to plugging/unplugging power in Phosh, if safe and permitted.
5. Disable autostart with the remove helper, log out/in, verify the normal
   Phosh desktop returns without auto-opening OpeniPod, and verify music,
   themes and saved settings are unchanged.

No phone acceptance is implied by passing the host-only script. Do not flash,
modify display-manager units or bypass a locked phone to perform these checks.
