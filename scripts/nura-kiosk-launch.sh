#!/bin/sh
set -eu

player=${OPENIPOD_PLAYER:-"$HOME/.local/bin/openipod"}
music_dir="$HOME/Music"
window_title="OpeniPod"
timeout=60

player_windows() {
	awk -v title="$window_title" '{
		id = $1
		sub(/^[^[:space:]]+[[:space:]]+[^[:space:]]+[[:space:]]+[^[:space:]]+[[:space:]]+/, "")
		if ($0 == title) print id
	}'
}

if [ ! -x "$player" ]; then
	printf 'OpeniPod executable is missing or not executable: %s\n' "$player" >&2
	exit 1
fi

if [ -z "${DISPLAY:-}" ]; then
	printf 'DISPLAY is unset; OpeniPod needs an X11 or XWayland session.\n' >&2
	exit 1
fi

if ! command -v wmctrl >/dev/null 2>&1; then
	printf 'wmctrl is required to request fullscreen mode.\n' >&2
	exit 1
fi

# An empty XWayland session may publish its client list only after the first
# window opens. Check the window manager itself before taking the snapshot.
elapsed=0
until wmctrl -m >/dev/null 2>&1; do
	if [ "$elapsed" -ge "$timeout" ]; then
		printf 'Timed out waiting for the window manager.\n' >&2
		exit 1
	fi
	sleep 1
	elapsed=$((elapsed + 1))
done
window_list=$(wmctrl -l 2>/dev/null || true)
existing_windows=$(printf '%s\n' "$window_list" | player_windows)

"$player" --music-dir "$music_dir" --scale 1 &
player_pid=$!

elapsed=0
while [ "$elapsed" -lt "$timeout" ]; do
	if ! kill -0 "$player_pid" 2>/dev/null; then
		wait "$player_pid"
		exit $?
	fi

	if window_list=$(wmctrl -l 2>/dev/null); then
		window_id=$(printf '%s\n' "$window_list" | player_windows |
			awk -v old="$existing_windows" '!index("\n" old "\n", "\n" $0 "\n") { print; exit }')
		if [ -n "$window_id" ] && wmctrl -i -r "$window_id" -b add,fullscreen; then
			wait "$player_pid"
			exit $?
		fi
	fi

	sleep 1
	elapsed=$((elapsed + 1))
done

printf 'Timed out waiting for the OpeniPod window to become fullscreen.\n' >&2
kill "$player_pid" 2>/dev/null || true
wait "$player_pid" 2>/dev/null || true
exit 1
