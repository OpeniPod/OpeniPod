#!/bin/sh
# Disable ONLY the OpeniPod-generated user autostart. Keep music and player.
set -eu

if [ "$#" -ne 0 ]; then
	printf 'Usage: %s\n' "$0" >&2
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
config_home=${XDG_CONFIG_HOME:-"$HOME/.config"}
case "$config_home" in
	/*) ;;
	*) printf 'XDG_CONFIG_HOME must be absolute.\n' >&2; exit 1 ;;
esac
entry="$config_home/autostart/openipod-phosh.desktop"
for managed_dir in "$config_home" "$config_home/autostart"; do
	if [ -L "$managed_dir" ]; then
		printf 'Refusing symlinked destination directory: %s\n' "$managed_dir" >&2
		exit 1
	fi
done
if [ -L "$entry" ]; then
	printf 'Refusing symlinked autostart entry: %s\n' "$entry" >&2
	exit 1
fi
if [ ! -e "$entry" ]; then
	printf 'OpeniPod Phosh autostart is already disabled.\n'
	exit 0
fi
if [ ! -f "$entry" ] ||
	! grep -Fxq 'X-OpeniPod-Managed=phosh-autostart-v1' "$entry" ||
	! grep -Fxq 'OnlyShowIn=Phosh;' "$entry" ||
	! grep -q '^Exec=.*openipod-phosh-launch' "$entry"; then
	printf 'Autostart is not a recognized OpeniPod Phosh entry; refusing removal: %s\n' "$entry" >&2
	exit 1
fi
rm -- "$entry"
printf 'OpeniPod Phosh autostart disabled. Player, launcher, music and settings kept.\n'
