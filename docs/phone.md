# Run OpeniPod on Nura

Develop on a Linux laptop, check the app in Nura with QEMU, then test the
same source on a physical phone. The test targets are Xiaomi Redmi 4X
(`santoni`) and Google Pixel 4a (`sunfish`). On a physical phone, start
with Nura (formerly postmarketOS) booted into a graphical session.

For a phone that boots to the lock screen, OpeniPod and a limited system shade,
use the [dedicated Phosh installation](phosh-player.md). The KWin VM steps
below launch a different test environment without a lock screen or panel.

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

## Build a QEMU image that boots into OpeniPod

Start with a working **systemd** Nura image for `qemu-amd64` from the steps
above. Shut down the VM before copying its disk. Keep the original Nura
image as the starting point for future builds.

On the host, set `NURA_BASE_IMAGE` to the path to the raw Nura disk and make a
standalone copy. This example uses the OVMF firmware files from Debian.

```sh
qemu-img convert -f raw -O qcow2 "$NURA_BASE_IMAGE" openipod-qemu.qcow2
cp /usr/share/OVMF/OVMF_VARS_4M.fd openipod-ovmf-vars.fd
```

Boot the copy with QEMU. The serial console stays available in the terminal.

```sh
qemu-system-x86_64 -machine q35,accel=kvm:tcg -m 4096 -smp 2 \
  -drive if=pflash,format=raw,readonly=on,file=/usr/share/OVMF/OVMF_CODE_4M.fd \
  -drive if=pflash,format=raw,file=openipod-ovmf-vars.fd \
  -drive if=virtio,format=qcow2,file=openipod-qemu.qcow2 \
  -device virtio-vga -device virtio-tablet-pci \
  -audiodev pa,id=audio -device ich9-intel-hda -device hda-output,audiodev=audio \
  -serial mon:stdio
```

In the copy, check out the desired OpeniPod revision and follow the package
build and install steps below. Run the following as the regular Nura user
who should own the music library. Replace `plasma-mobile.service` with the
current display-manager unit if your base uses a different one.

```sh
sudo systemctl disable plasma-mobile.service
unit=$(systemd-escape --template=openipod-system@.service "$(id -un)")
sudo systemctl enable "$unit"
sudo reboot
```

On reboot OpeniPod starts directly on the first virtual terminal and uses
`~/Music`. This dedicated VM session starts without a lock screen. After
the player exits or its session fails, the terminal shows a
console login. You can also use the serial console to restore the previous
display manager. For the Plasma Mobile base, run:

```sh
unit=$(systemd-escape --template=openipod-system@.service "$(id -un)")
sudo systemctl disable "$unit"
sudo systemctl enable --force plasma-mobile.service
sudo reboot
```

For recovery at boot, add `systemd.unit=multi-user.target` to the kernel
command line to start with console logins. The configured disk
`openipod-qemu.qcow2` is the bootable output. Shut down before copying it.

## Redmi 4X system image

Use the systemd Nura port for Xiaomi Redmi 4X (`santoni`, ARM64).
In `pmbootstrap init` select vendor `qcom` and device `msm89x7`.
Build and export a base image. Keep a copy of the working Nura image for
rollback. The same `qcom-msm89x7` port supports other phones, but the
checks below are for Redmi 4X.

```sh
pmbootstrap install
pmbootstrap export
```

Build the ARM64 OpeniPod package using the [package steps below](#install-the-openipod-session).
On a build machine that can run ARM64 Linux userspace, copy the Nura image
before mounting its root filesystem. The example assumes the unencrypted
layout with a boot partition followed by an ext4 root partition. Verify
this layout before mounting and use an empty directory for the mount point.

```sh
cp --sparse=always --reflink=auto "$NURA_IMAGE" openipod-redmi-4x.img
loop=$(sudo losetup --find --show --partscan openipod-redmi-4x.img)
lsblk -f "$loop"
mkdir -p redmi-root
sudo mount "${loop}p2" redmi-root
root=$(realpath redmi-root)
```

Install the package in the mounted system. The chroot needs network access
to resolve the package dependencies. On an x86-64 build host, enable
ARM64 user emulation with binfmt before running the chroot. The default
user is the account selected in `pmbootstrap init`. Set `NURA_USER` to
that account and `OPENIPOD_APK` to the ARM64 package path.

```sh
sudo install -m 644 "$OPENIPOD_APK" "$root/tmp/openipod.apk"
sudo chroot "$root" apk update
sudo chroot "$root" apk add --allow-untrusted /tmp/openipod.apk
sudo rm "$root/tmp/openipod.apk"

previous=$(basename "$(readlink "$root/etc/systemd/system/display-manager.service")")
unit=$(systemd-escape --template=openipod-system@.service "$NURA_USER")
sudo systemctl --root="$root" enable "$unit" &&
  sudo systemctl --root="$root" is-enabled "$unit" &&
  sudo systemctl --root="$root" disable "$previous" &&
  sudo systemctl --root="$root" mask "$previous"
sudo umount "$root"
sudo losetup --detach "$loop"
```

Mask the previous display manager because Nura can enable it again on first
boot. On Redmi 4X, an enabled greetd starts a login screen on tty7 and takes
the display away from OpeniPod on tty1.

On a successful boot, the dedicated session should start fullscreen
without a login prompt. Set up
SSH with a key on the base image and confirm that it works over USB before
switching sessions on a test phone. To return to the console without a
keyboard attached to the phone, connect over SSH, set `NURA_USER` to the
account configured in the image, and stop the unit:

```sh
unit=$(systemd-escape --template=openipod-system@.service "$NURA_USER")
sudo systemctl stop "$unit"
```

To restore the original graphical session over SSH, set `NURA_USER` to
the configured account and `previous` to the display manager recorded during
setup. For example, use
`greetd.service` on Phosh or `plasma-mobile.service` on Plasma Mobile.

```sh
unit=$(systemd-escape --template=openipod-system@.service "$NURA_USER")
sudo systemctl unmask "$previous" &&
  sudo systemctl enable --force "$previous" &&
  sudo systemctl disable "$unit" &&
  sudo reboot
```

### Flash and recover

Use this procedure on a Redmi 4X with an unlocked bootloader and working
[lk2nd](https://github.com/msm8916-mainline/lk2nd#usage). Flashing overwrites
the phone's `userdata` partition. Verify the phone says **Redmi 4X
(santoni)** in lk2nd before proceeding. Enter lk2nd Fastboot by holding
Volume Down when lk2nd starts, then select Continue after flashing.

```sh
fastboot devices
fastboot flash userdata openipod-redmi-4x.img
```

If OpeniPod fails to start and SSH is unavailable, return to lk2nd with
the hardware buttons and flash the saved working Nura image to
`userdata`. This replaces the test image and its data.

See the [device acceptance checklist](testing.md#redmi-4x-system-image)
before distributing a phone image.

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

### Cross-build the ARM64 package on an x86-64 Linux host

The native package command above remains the default. For an existing
pmbootstrap Redmi build environment, the same packaging script also supports
an unprivileged cross-build. It reads the `chroot_rootfs_qcom-msm89x7` sysroot
and `chroot_native` under the pmbootstrap work directory. The device sysroot
must already contain the ARM64 GCC/binutils, musl development files,
pkgconf and ALSA development files; the native chroot must contain
apk-tools 3 and the static x86-64 `qemu-aarch64` executable. Prepare these
dependencies through pmbootstrap before using this mode. Do not copy
libraries from a different target architecture.

The host needs Go 1.23 or newer, Clang, pkg-config, GNU readelf, coreutils,
and util-linux unshare with unprivileged user namespaces enabled. No host
binfmt registration or root privilege is required by this build mode.
If user namespaces are disabled, use the native package workflow instead;
do not change host security settings solely for packaging.

From the exact revision to be tested, in a clean checkout:

```sh
PMB_WORK="$HOME/.local/var/pmbootstrap" # or your actual work directory
rev=$(git rev-parse HEAD)
out="$HOME/Downloads/OpeniPod-builds/$rev"
SOURCE_DATE_EPOCH=$(git show -s --format=%ct HEAD) \
  ./scripts/build-nura-package.sh --arm64-pmbootstrap "$PMB_WORK" 0.1.0-r3 "$out"
(cd "$out" && sha256sum -c openipod-0.1.0-r3-aarch64.apk.sha256)
```

Record the source revision, package version, toolchain/sysroot versions and
checksum with the test results. Setting SOURCE_DATE_EPOCH normalizes
package file timestamps. Repeat builds with the same source, tools,
dependencies and epoch can be compared byte-for-byte; this does not pin the
rolling Nura repositories or guarantee identical builds across toolchains.

For an already provisioned dedicated test image, the host APK executable
can install an update into a **copy** of its root filesystem without ARM64
binfmt. With the new image mounted as above and all runtime dependencies
already installed, use the native musl loader and APK executable:

```sh
native="$PMB_WORK/chroot_native"
OPENIPOD_APK="$out/openipod-0.1.0-r3-aarch64.apk"
unit=$(systemd-escape --template=openipod-system@.service "$NURA_USER")
sudo "$native/lib/ld-musl-x86_64.so.1" \
  --library-path "$native/lib:$native/usr/lib" "$native/sbin/apk" \
  --root "$root" --arch aarch64 --network=no \
  add --scripts=no --simulate --allow-untrusted "$OPENIPOD_APK"
sudo "$native/lib/ld-musl-x86_64.so.1" \
  --library-path "$native/lib:$native/usr/lib" "$native/sbin/apk" \
  --root "$root" --arch aarch64 --network=no \
  add --scripts=no --allow-untrusted "$OPENIPOD_APK"
sudo sha256sum "$root/usr/bin/openipod"
sudo systemctl --root="$root" is-enabled "$unit"
```

This offline update is suitable for the existing dedicated OpeniPod
package, which has no install scripts, not for general provisioning of a
fresh Nura rootfs. If dependencies are missing, use the native image
assembly procedure with working package repositories and scripts.
Check the installed executable hash against the package metadata
(`apk adbdump`), then unmount and detach the loop device even after a
failed installation. Never mount or change the saved recovery image.
After unmounting, record the new image SHA256. A successful offline
installation does not establish that the image boots on the phone.

### Choose the phone session

For a dedicated music player follow the [Phosh profile](phosh-player.md).
The package includes the optional Phosh drop-in, shell module source and
shade generator. The default KWin/XWayland image has no system panel.

To try the player on a normal Phosh desktop, keep the current login manager
and use the native Wayland launcher. When a working Nura phone
already exposes USB SSH, verify its host key on the device before trusting
it, and transfer the locally built package by SCP instead of reflashing.
Install it using the package command above, and launch the installed
player from the existing graphical session with
`OPENIPOD_NATIVE_PANEL=1 openipod --platform wayland`. GTK 3 must be
available in that session. For opt-in autostart and safe removal, see the
[Phosh user-session guide](phosh.md). The package installs the helpers under
`/usr/libexec/openipod/` but does not enable them. Do not disable or mask
Phosh's display manager for this user-session test.

A package upgrade or successful QEMU test does not verify a cold boot of
the dedicated Redmi image, physical touch, volume buttons, speaker,
headphones, charging or recovery after lock. Record these separately
using the device acceptance checklist.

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

For native Wayland output on ARM64 or x86-64, launch the same player with
`--platform wayland`. This mode uses the session's `WAYLAND_DISPLAY` and GTK 3
at runtime. Set `OPENIPOD_NATIVE_PANEL=1` in a dedicated Phosh session to use
native Wayland automatically and maximize within the shell's work area. An X11 or
XWayland launch uses `DISPLAY`.

The player tries to open the default ALSA playback device on startup. If the
output is unavailable, OpeniPod displays an error and keeps the library open.
Restore the audio route and select a track again in the same window.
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
