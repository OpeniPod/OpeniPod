# Run OpeniPod on Nura

Develop on a Linux laptop, check the app in Nura with QEMU, then test the
same source on a physical phone. The test targets are Xiaomi Redmi 4X
(`santoni`) and Google Pixel 4a (`sunfish`). On a physical phone, start
with Nura (formerly postmarketOS) booted into a graphical session.

## Nura in QEMU

To create a VM on an x86-64 Linux laptop, install
[pmbootstrap](https://docs.nura.eco/pmbootstrap/main/installation.html)
and QEMU with graphical support. In `pmbootstrap init`, select vendor
`qemu`, device `amd64`, and the `plasma-mobile` interface. Then run:

```sh
pmbootstrap install
pmbootstrap qemu --image-size=8G --memory=4096 --display=gtk --audio=pa --host-qemu --tablet
```

The launch example uses the host QEMU and a PulseAudio-compatible audio
server. For an existing VM, run the second command without `--image-size=8G`.
See the [QEMU options](https://docs.nura.eco/pmbootstrap/main/usage.html#pmbootstrap-qemu)
for other display and audio configurations. Keep the VM image between runs
and update the application inside it as you develop.

## Install the OpeniPod session

Build the package from the repository root in Nura with apk-tools 3 and the
build dependencies below. Use an x86-64 environment for the QEMU image or an
ARM64 environment for the phones. The version in this example is a local
build version.

```sh
sudo apk add go build-base pkgconf alsa-lib-dev fakeroot
./scripts/build-nura-package.sh 0.1.0-r0 /tmp
sudo apk add --allow-untrusted "/tmp/openipod-0.1.0-r0-$(apk --print-arch).apk"
```

Use `--allow-untrusted` for a local package you built yourself. Installation
registers **OpeniPod** as a Wayland session. Select it from the login screen and
sign in as usual. The player opens fullscreen and uses `~/Music`. Press `q` on
a connected keyboard to return to the login screen.

The systemd Plasma Mobile image can start `plasma-mobile.service` directly,
without a login screen. To use a session menu on that image, install Plasma
Login Manager and switch the display-manager service from a terminal:

```sh
sudo apk add plasma-login-manager
sudo systemctl disable plasma-mobile.service
sudo systemctl enable --force plasmalogin.service
sudo reboot
```

The **Plasma Mobile** entry is still available in the menu. To remove the
OpeniPod session, sign into your normal session and run `sudo apk del openipod`.
To restore the Plasma Mobile direct start as well, run:

```sh
sudo systemctl disable plasmalogin.service
sudo systemctl enable --force plasma-mobile.service
sudo reboot
```

## Build and launch in Nura

Use these steps in the VM or on a phone. Install the build dependencies as an
administrator. Use `doas` in place of `sudo` if that is how your image is
configured.

```sh
sudo apk add go build-base pkgconf alsa-lib-dev
```

Install `xwayland` with `sudo apk add xwayland` if your Wayland session
supports XWayland but the package is missing.

Copy the source checkout into Nura. Put a test MP3 in your writable
`~/Music` directory. From a terminal in the graphical session, run
the following in the checkout as your regular user:

```sh
go version
CGO_ENABLED=1 go build -o player ./cmd/player
./player --music-dir "$HOME/Music" --scale 1
```

Use Go 1.23 or later. Building in Nura uses its own C toolchain and ALSA
libraries. An x86-64 VM build targets the VM; build from the same
source in ARM64 Nura for the phones.

The window needs X11 or XWayland. If it fails to open, check that the
graphical session provides X11 access and sets `DISPLAY`. The player
tries to open the default ALSA playback device on startup. If the output is
unavailable, OpeniPod displays an error and keeps the library open. Restore
the audio route and select a track again in the same window.
On a PulseAudio or PipeWire setup, this may require the session's ALSA
compatibility configuration.

If the output disappears after playback starts, OpeniPod keeps the track and
tries to reconnect. Playback continues when the output returns. A paused track
stays paused until you resume it.

Use the [on-screen controls](controls.md#on-screen-controls) with the mouse
in QEMU and check whether your phone's session delivers taps as pointer
clicks. For the initial launch and audio checks, a connected keyboard works
with the [keyboard controls](controls.md#keyboard).

## Full-screen kiosk session

Install `wmctrl` with `sudo apk add wmctrl` if it is missing. Build the player
in the Nura checkout, then enable user-level autostart:

```sh
CGO_ENABLED=1 go build -o player ./cmd/player
./scripts/install-nura-kiosk.sh ./player
```

The installer places the binary and launcher under `~/.local/bin` and creates
an XDG autostart entry under `~/.config/autostart` (or
`$XDG_CONFIG_HOME/autostart`). At the next graphical login, the launcher starts
OpeniPod with `~/Music` and asks the X11/XWayland window manager to make the
window full-screen. Put a local MP3 in `~/Music` before starting the player.
The launcher reports an error if it cannot find the executable, `DISPLAY`,
`wmctrl`, or the OpeniPod window.

To return to the normal desktop, close OpeniPod with `q`, switch to Konsole,
and run this from the source checkout:

```sh
./scripts/remove-nura-kiosk.sh
```

This disables autostart without removing the installed player. Log out and
back in to start a normal session. If the Plasma Mobile logout control is not
visible, end the current user session from Konsole with:

```sh
sudo loginctl terminate-user "$USER"
```

Use the
[on-screen controls](controls.md#on-screen-controls) to select and play tracks
without a keyboard. This requires the graphical session to deliver touchscreen
taps as primary pointer clicks.

After the VM check, test launch, local MP3 playback, audio routing and
behavior after screen lock on each real phone. Record which device,
Nura version and output were tested. See the [test guide](testing.md)
for the checks to run.
