# Product context

## Vision

OpeniPod is a simple, iPod-inspired player for local music on phones running
Nura. It aims to make an older phone useful as a dedicated music player with a
clear interface and reliable playback. The target phone image boots directly
into OpeniPod as its primary interface.

OpeniPod targets phones capable of running Nura. The Xiaomi Redmi 4X
(santoni) and Google Pixel 4a (sunfish) are the initial physical test targets.
The player is developed on a laptop and checked in Nura/QEMU before hardware
tests. See the [phone guide](phone.md).

## Product decisions

A human makes the final decision on project direction, supported platforms,
feature scope and priorities, and significant changes to the user experience.
Record decisions in the relevant issue or pull request. Update this document
when a decision changes the project's direction, principles, or constraints.

## Product principles

- Keep browsing and playback available offline. Offer explicit online search
  and downloads inside the player. Keep typed searches local until the user
  chooses online search. Downloaded tracks join the existing local library.
- Make playback status and the current track easy to understand.
- Keep battery level and charging status visible through the system panel in
  native Phosh. Do not duplicate its pull-down shade.
- Keep the lock screen, player and native shade in the dedicated Phosh
  profile. Keep the clock, battery percentage, brightness, system volume,
  flashlight, orientation lock, screen lock and power off accessible.
- Use Vinyl by default. Let people start with Vinyl or Cassette, choose
  cover art or hide the artwork, and position individual Now Playing
  controls in the local theme editor. Keep touch seeking and icon controls.
- Support keyboard input for laptop and QEMU development, and touch controls
  for phone use.
- Prefer predictable playback and safe recovery from missing files, audio
  errors, and interrupted sessions.
- Keep routine development and functional checks possible in Nura/QEMU.
- Use the display size and scale reported by the graphical session. Keep
  device-specific settings in the image or platform integration.
- Reserve physical-device checks for behavior that depends on a phone, such as
  touch delivery, audio routing, screen lock, and suspend.
- Ask for human feedback on sound quality, visual design, and ease of use.
  Automated tests cannot fully judge these qualities.

## Current product state

The application is a Go graphical player with a filesystem music library,
MP3 and FLAC playback, and persistent volume, equalizer, repeat and shuffle
settings. Its desktop window supports keyboard and pointer input. Nura uses
ALSA audio and supports X11, XWayland and native Wayland (with GTK 3 on Linux
ARM64 and x86-64).

Feature availability can change as Issues are completed and merged. The
[architecture guide](architecture.md) describes the current implementation.
The [test guide](testing.md) describes automated checks and the laptop, QEMU,
and phone test matrix.

## Near-term priorities

Use the linked Issues as the current backlog. Their presence here does not
mean their changes have already been merged.

- Nura session and install flow: [#39](https://github.com/OpeniPod/OpeniPod/issues/39),
  [#48](https://github.com/OpeniPod/OpeniPod/issues/48)
- Playback and library improvements: [#43](https://github.com/OpeniPod/OpeniPod/issues/43),
  [#44](https://github.com/OpeniPod/OpeniPod/issues/44),
  [#45](https://github.com/OpeniPod/OpeniPod/issues/45),
  [#46](https://github.com/OpeniPod/OpeniPod/issues/46),
  [#47](https://github.com/OpeniPod/OpeniPod/issues/47)
- Playback settings and display: [#13](https://github.com/OpeniPod/OpeniPod/issues/13),
  [#49](https://github.com/OpeniPod/OpeniPod/issues/49),
  [#51](https://github.com/OpeniPod/OpeniPod/issues/51)
- Customizable player design: [#52](https://github.com/OpeniPod/OpeniPod/issues/52)

Check the linked Issues and pull requests for their live state before planning
work. Follow dependencies written in the Issues.

## Constraints and acceptance

- Develop and run automated checks on a Linux laptop; use Nura/QEMU for
  graphical and playback checks that need a Nura session.
- Do not require a physical phone for changes that can be verified reliably
  with automated tests or QEMU.
- When a change affects sound, appearance, touch, or device-specific behavior,
  provide a short human acceptance procedure and expected result.
- Test phone-specific behavior on the relevant physical target and record the
  device and Nura version.
- Keep decisions about playback and mutable application state in the
  application core. The UI presents state and sends user actions to the app.
  See the [architecture guide](architecture.md).
