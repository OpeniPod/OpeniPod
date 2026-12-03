#!/bin/sh
# Opt-in OpeniPod user-session launcher. The system Phosh panel owns the shade.
set -eu

if [ "$#" -gt 1 ]; then
	printf 'Usage: %s [path-to-openipod]\n' "$0" >&2
	exit 2
fi

player=${1:-/usr/bin/openipod}
case "$player" in
	/*) ;;
	*) printf 'Player path must be absolute: %s\n' "$player" >&2; exit 2 ;;
esac
if [ ! -f "$player" ] || [ ! -x "$player" ]; then
	printf 'OpeniPod player is missing or not executable: %s\n' "$player" >&2
	exit 1
fi
if [ -z "${HOME:-}" ] || [ -z "${WAYLAND_DISPLAY:-}" ]; then
	printf 'OpeniPod Phosh launcher requires HOME and a native Wayland session.\n' >&2
	exit 1
fi

# The GTK window is maximized within the Phosh work area. No compositor,
# status bar, quick-settings panel, or screen-lock service is replaced.
exec env OPENIPOD_NATIVE_PANEL=1 OPENIPOD_SYSTEM_CONTROLS=0 GDK_BACKEND=wayland \
	"$player" --platform wayland --music-dir "$HOME/Music" --scale 1
