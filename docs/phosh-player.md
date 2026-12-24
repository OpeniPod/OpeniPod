# A dedicated OpeniPod phone with Phosh

Use this profile for a spare music player running **systemd Nura and Phosh
0.59.0**. It keeps the native lock screen, volume overlay and pull-down shade.
Unlocking leads to OpeniPod. A bottom swipe does not open the launcher. If
you close the player, systemd starts it again after two seconds.

The shade keeps time, battery percentage, brightness, system volume, the
Wi-Fi toggle, flashlight, orientation lock, screen lock and power off. Phosh
hides controls whose hardware is missing. Cellular, Bluetooth, VPN and extra
plugin controls, the Settings button and app overview stay hidden. The Wi-Fi
tile toggles Wi-Fi. Its long press does not open Settings. This profile removes
the Sound Settings shortcut from the volume menu and the emergency-call
shortcut from the power menu. **Use a spare player and keep a separate phone
for calls.**

This profile limits the visible interface. It does not isolate applications
or disable radios, SSH, hardware shortcuts or access to the user's files.
The boot service starts a user session before the lock screen authenticates
you. Use a real lock PIN, keep backups and verify recovery access first.

## 1. Prepare a working phone

Start with the Nura image and kernel for your own device. Test Phosh, audio,
brightness, screen locking and SSH over USB before changing login behavior.
Keep the SSH key and verify the host fingerprint. The Redmi 4X is the
reference device. Other phones need working Phosh and hardware drivers.

Build the [native Nura package](phone.md#install-the-openipod-session) or use
a trusted build for your architecture. Copy the package and matching
`.sha256` file to the phone. For example, on a Nura ARM64 phone with release
`0.1.0-r5`, run these commands from the directory containing both files.
Verify the expected digest with the person who built it before installing
an unsigned package.

```sh
sha256sum -c openipod-0.1.0-r5-aarch64.apk.sha256 &&
  sudo apk add --allow-untrusted ./openipod-0.1.0-r5-aarch64.apk
sudo apk add python3 dconf glib-dev build-base pkgconf py3-gobject3 gtk4.0 networkmanager
phosh-session --version
```

The package supplies the player, launcher, system unit, profile sources and
installer. The build tools compile a small native GTK module on the device.
No other model's disk image or prebuilt shell module is needed.

The packaged **Settings → Wi-Fi** picker uses GTK 4 and NetworkManager
via PyGObject in a separate window. Phosh handles the password prompt.
The player does not receive or log network passwords. To test, turn Wi-Fi
on in the shade, connect in the picker, then toggle Wi-Fi off and on to
check reconnection. Verify that long-pressing the tile cannot open system
settings and that the lock screen still works.

## 2. Install the user profile

Use the regular account that runs Phosh. Keep an SSH terminal open. From
an SSH login, point commands at your running user session first.

```sh
export XDG_RUNTIME_DIR="/run/user/$(id -u)"
export DBUS_SESSION_BUS_ADDRESS="unix:path=$XDG_RUNTIME_DIR/bus"
systemctl --user is-active mobi.phosh.Shell.service
gsettings get mobi.phosh.shell.lockscreen require-unlock
gsettings get org.gnome.desktop.screensaver lock-enabled
```

Both lock settings must be `true`. Confirm that locking and unlocking work on
the actual device. Check that the normal player can start from a Phosh
terminal with `/usr/libexec/openipod/openipod-phosh-launch.sh`, then close it.

```sh
profile=/usr/libexec/openipod/phosh-player.py
python3 "$profile" check &&
  python3 "$profile" install
```

The check compiles the module and validates all five GTK templates in a
temporary folder. A conflicting autostart, an older panel override, a changed
shell layout or a disabled lock prevents a fresh installation. If you enabled
[ordinary Phosh autostart](phosh.md), disable it with its own removal helper
first. Keep backups of custom launchers and drop-ins. Avoid running two
players or two shell modules. Music, JSON themes, player settings, passwords
and the boot partition stay in place.

With an existing Phosh login, sign out and back in or reboot to test the
profile. This still uses your original display manager. Check the user
services from SSH before enabling direct boot.

```sh
systemctl --user status mobi.phosh.Shell.service openipod-panel.service
journalctl --user -b -u mobi.phosh.Shell.service -u openipod-panel.service
```

## 3. Boot directly to the locked player

Only perform this step once the user profile works and you have tested SSH
recovery. These commands target a standard Nura installation with a single
enabled display manager and no other service owning tty1. If your device
already has a dedicated session or overrides, inspect them before changing
it. Do not mix the separate KWin boot instructions with this profile.

```sh
unit=$(systemd-escape --template=openipod-system@.service "$(id -un)")
previous=$(systemctl show display-manager.service -p Id --value)
printf 'Current display manager: %s\nPlayer unit: %s\n' "$previous" "$unit"
systemctl is-enabled "$previous"
systemctl get-default
systemctl cat "$unit"
```

Record the exact original service name for recovery, for example
`greetd.service`. Continue only if it is enabled, the default is
`graphical.target`, the player unit has no other overrides and the phone
does not require a separate login manager for decryption. As the same
user, install the drop-in without overwriting an existing file.

```sh
conf="/etc/systemd/system/$unit.d/91-openipod-panel-only.conf"
src=/usr/libexec/openipod/openipod-system-phosh.conf
test -n "$previous" && test "$previous" != "$unit" &&
  systemctl is-enabled --quiet "$previous" &&
  sudo mkdir -p "/etc/systemd/system/$unit.d" &&
  sudo ln -s "$src" "$conf" &&
  sudo systemctl daemon-reload &&
  sudo systemctl enable "$unit" &&
  sudo systemctl disable "$previous"
systemctl show "$unit" -p ExecStart
systemctl is-enabled "$unit" "$previous"
```

Check for `/usr/bin/phosh-session`, an enabled player unit and a disabled
original display manager before rebooting. Do not reboot after a failed
step. Use the recovery commands instead. No change to the running login
manager is necessary during setup.

On the phone, reboot, confirm that you must unlock the screen and then check
the following.

- Unlock into the player and swipe up from the bottom. The app list stays hidden.
- Pull down from the top. Check the time, battery percentage, brightness,
  volume, flashlight and orientation lock. Check lock and power off without
  confirming a shutdown.
- Test the physical volume buttons, volume overlay and playback with the
  screen off. Press power and unlock again.
- Tap the arrow beside the volume slider. Switch between available outputs
  under **Output Devices**. The check mark should follow your choice and
  the menu should have no **Sound Settings** button.
- Exit the player using an attached keyboard. It should reopen within a few
  seconds. Five rapid failures stop the restart loop. Inspect the journal.

## Recovery and upgrades

From SSH, set the user bus variables from step 2. If you enabled direct
boot, restore your recorded display manager first. Substitute its actual
name below. The check protects an unrelated replacement configuration.

```sh
previous=greetd.service
unit=$(systemd-escape --template=openipod-system@.service "$(id -un)")
conf="/etc/systemd/system/$unit.d/91-openipod-panel-only.conf"
test "$(readlink "$conf")" = /usr/libexec/openipod/openipod-system-phosh.conf &&
  sudo systemctl enable "$previous" &&
  sudo systemctl disable "$unit" &&
  sudo unlink "$conf" &&
  sudo systemctl daemon-reload
systemctl is-enabled "$previous"
```

For either boot mode, remove the profile **before** uninstalling OpeniPod
or upgrading Phosh. Reboot after verifying the restored display manager.

```sh
python3 /usr/libexec/openipod/phosh-player.py remove
```

Removal verifies the installed files, restores saved dconf values or
inherited defaults, and keeps settings changed since installation. If a
managed file changed, inspect it and its backup before continuing. After
a Phosh upgrade repeat the compatibility check on the new version.

To deploy a profile change from a newer OpeniPod package, run these commands
as the regular Phosh user from an SSH-connected session. Keep SSH recovery
available if direct boot is enabled. The installer will not replace a profile
that already has an install manifest.

```sh
python3 /usr/libexec/openipod/phosh-player.py remove
# Install the newer OpeniPod package, then:
python3 /usr/libexec/openipod/phosh-player.py check &&
  python3 /usr/libexec/openipod/phosh-player.py install
```

Reboot after installation to load the updated shade resources.

## How to reproduce the panel

The installer stores its backup, compiled module and UI overrides under
`~/.local/share/openipod-panel/`. The user unit
`~/.config/systemd/user/openipod-panel.service` runs the existing native
Wayland launcher. Only the Phosh shell gets the GTK module and resource
overlay through `mobi.phosh.Shell.service.d/90-openipod-panel.conf`.

To inspect the generated templates separately, run this from a checkout
with an unused output path.

```sh
python3 scripts/build-phosh-shade.py \
  --library /usr/lib/libphosh-0.45.so.0 --output ./phosh-preview
```

The generator reads the installed top panel, settings, audio settings,
quick settings and power menu from libphosh. It preserves Phosh's own
battery and audio bindings. The [GTK module](https://docs.gtk.org/gtk3/running.html) sets
[Phosh's overview visibility](https://world.pages.gitlab.gnome.org/Phosh/phosh/class.Shell.html)
and disables shortcuts to Settings and logout. The
[GLib resource overlay](https://docs.gtk.org/gio/struct.Resource.html)
leaves the packaged shell resources intact.
