#!/bin/sh
# Install an opt-in XDG autostart entry for a regular Phosh user session.
set -eu

if [ "$#" -gt 1 ]; then
	printf 'Usage: %s [path-to-openipod]\n' "$0" >&2
	exit 2
fi
if [ -z "${HOME:-}" ]; then
	printf 'HOME must be set.\n' >&2
	exit 1
fi
case "$HOME" in
	/*) ;;
	*) printf 'HOME must be an absolute path.\n' >&2; exit 1 ;;
esac

player=${1:-/usr/bin/openipod}
if [ ! -f "$player" ] || [ ! -x "$player" ]; then
	printf 'OpeniPod player is missing or not executable: %s\n' "$player" >&2
	exit 1
fi
case "$player" in
	/*) ;;
	*) player="$(pwd -P)/$player" ;;
esac

config_home=${XDG_CONFIG_HOME:-"$HOME/.config"}
case "$config_home" in
	/*) ;;
	*) printf 'XDG_CONFIG_HOME must be absolute.\n' >&2; exit 1 ;;
esac

script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd -P)
launcher_source="$script_dir/openipod-phosh-launch.sh"
bin_dir="$HOME/.local/bin"
launcher="$bin_dir/openipod-phosh-launch"
autostart_dir="$config_home/autostart"
entry="$autostart_dir/openipod-phosh.desktop"
if [ -e "$config_home/systemd/user/openipod-panel.service" ]; then
	printf 'Remove the dedicated Phosh profile before adding desktop autostart.\n' >&2
	exit 1
fi

# Refuse to follow a symlink at any location we manage. Other pre-existing
# user files, including the dedicated kiosk autostart, belong to their owners.
for managed_dir in "$HOME/.local" "$bin_dir" "$config_home" "$autostart_dir"; do
	if [ -L "$managed_dir" ]; then
		printf 'Refusing symlinked destination directory: %s\n' "$managed_dir" >&2
		exit 1
	fi
done
for managed_file in "$launcher" "$entry"; do
	if [ -L "$managed_file" ]; then
		printf 'Refusing symlinked destination file: %s\n' "$managed_file" >&2
		exit 1
	fi
done

# An existing launcher must be byte-for-byte identical. This prevents a
# previous/custom launcher from being silently replaced by our helper.
if [ -e "$launcher" ] && { [ ! -f "$launcher" ] || ! cmp -s "$launcher_source" "$launcher"; }; then
	printf 'OpeniPod Phosh launcher exists with different contents: %s\n' "$launcher" >&2
	exit 1
fi

# Desktop Entry Exec has multiple layers of escaping for quotes, backslashes
# and shell metacharacters. Keep this helper simple: reject those uncommon path
# characters, support ordinary spaces, and double literal percent signs (%%).
desktop_quote() {
	case "$1" in
		*'
'*|*'\'*|*'"'*|*'$'*|*'`'*)
			printf 'Desktop Exec paths cannot contain newlines, backslashes, quotes, dollar signs or backticks.\n' >&2
			return 1 ;;
	esac
	value=$(printf '%s' "$1" | sed 's/%/%%/g')
	printf '"%s"' "$value"
}
launcher_exec=$(desktop_quote "$launcher")
player_exec=$(desktop_quote "$player")

# Generate the complete entry before touching installed files. Re-running
# this installer with identical arguments is safe; changing a binary path
# requires explicitly disabling the prior entry first.
expected_entry=$(cat <<END_DESKTOP
[Desktop Entry]
Type=Application
Name=OpeniPod (Phosh)
Comment=Local music player in the existing Phosh session
Exec=$launcher_exec $player_exec
Terminal=false
OnlyShowIn=Phosh;
X-GNOME-Autostart-enabled=true
X-OpeniPod-Managed=phosh-autostart-v1
END_DESKTOP
)
if [ -e "$entry" ] && { [ ! -f "$entry" ] || [ "$(cat "$entry")" != "$expected_entry" ]; }; then
	printf 'Existing Phosh autostart is different; refusing to overwrite: %s\n' "$entry" >&2
	exit 1
fi

# Refuse to create a second active OpeniPod startup entry. Detect both the
# old kiosk entry and custom-named .desktop entries that mention OpeniPod.
# Disabled entries (Hidden=true or X-GNOME-Autostart-enabled=false) do not run.
for other in "$autostart_dir"/*.desktop; do
	[ -f "$other" ] || continue
	[ "$other" = "$entry" ] && continue
	if grep -Eiq '^[[:space:]]*(Hidden[[:space:]]*=[[:space:]]*true|X-GNOME-Autostart-enabled[[:space:]]*=[[:space:]]*false)[[:space:]]*$' "$other"; then
		continue
	fi
	if grep -Eiq '^[[:space:]]*(Exec|Name)[[:space:]]*=.*openipod' "$other"; then
		printf 'Another OpeniPod autostart already exists: %s\n' "$other" >&2
		exit 1
	fi
done

mkdir -p "$bin_dir" "$autostart_dir"
staging=$(mktemp -d "$autostart_dir/.openipod-phosh.XXXXXX")
launcher_staging=
cleanup() {
	if [ -n "$launcher_staging" ]; then
		rm -f -- "$launcher_staging"
	fi
	rm -rf -- "$staging"
}
trap cleanup EXIT HUP INT TERM
printf '%s\n' "$expected_entry" > "$staging/openipod-phosh.desktop"
chmod 644 "$staging/openipod-phosh.desktop"
if [ ! -e "$launcher" ]; then
	launcher_staging=$(mktemp "$bin_dir/.openipod-phosh-launch.XXXXXX")
	cp "$launcher_source" "$launcher_staging"
	chmod 755 "$launcher_staging"
	# Hard-link within the destination filesystem to create without ever
	# replacing a file that appeared after the preflight collision checks.
	if ! ln -T -- "$launcher_staging" "$launcher"; then
		printf 'Launcher destination became occupied: %s\n' "$launcher" >&2
		exit 1
	fi
fi
if [ ! -e "$entry" ]; then
	if ! ln -T -- "$staging/openipod-phosh.desktop" "$entry"; then
		printf 'Autostart destination became occupied: %s\n' "$entry" >&2
		exit 1
	fi
fi
printf 'OpeniPod Phosh user autostart enabled for the next Phosh login.\n'
printf 'Disable without deleting music or settings: %s/remove-phosh-autostart.sh\n' "$script_dir"
