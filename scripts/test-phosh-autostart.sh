#!/bin/sh
# Offline user-session Phosh smoke test. Never touches the real home or phone.
set -eu

script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd -P)
installer="$script_dir/install-phosh-autostart.sh"
remover="$script_dir/remove-phosh-autostart.sh"
launcher="$script_dir/openipod-phosh-launch.sh"
root=$(mktemp -d "${TMPDIR:-/tmp}/openipod-phosh-test.XXXXXX")
trap 'rm -rf -- "$root"' EXIT HUP INT TERM

fail() {
	printf 'FAIL: %s\n' "$*" >&2
	exit 1
}

must_fail() {
	if "$@" > "$root/last-out" 2>&1; then
		fail "unexpected success: $*"
	fi
}

home="$root/user home"
xdg="$home/other config"
player_dir="$root/bin space"
player="$player_dir/openipod player"
mkdir -p "$home/Music" "$home/Themes" "$home/.config/openipod" "$player_dir"
printf 'unchanged mp3 data\n' > "$home/Music/sample.mp3"
printf 'unchanged theme\n' > "$home/Themes/test.json"
printf 'unchanged settings\n' > "$home/.config/openipod/settings.json"

cat > "$player" <<'END_PLAYER'
#!/bin/sh
{
	printf 'PANEL=%s\n' "${OPENIPOD_NATIVE_PANEL-}"
	printf 'CONTROLS=%s\n' "${OPENIPOD_SYSTEM_CONTROLS-}"
	printf 'GDK=%s\n' "${GDK_BACKEND-}"
	printf 'WAYLAND=%s\n' "${WAYLAND_DISPLAY-}"
	index=0
	for argument do
		printf 'ARG_%s=%s\n' "$index" "$argument"
		index=$((index+1))
	done
} > "$MOCK_PLAYER_LOG"
END_PLAYER
chmod 755 "$player"

expect_data_intact() {
	[ "$(cat "$home/Music/sample.mp3")" = 'unchanged mp3 data' ] || fail 'music changed'
	[ "$(cat "$home/Themes/test.json")" = 'unchanged theme' ] || fail 'theme changed'
	[ "$(cat "$home/.config/openipod/settings.json")" = 'unchanged settings' ] || fail 'settings changed'
}

entry="$xdg/autostart/openipod-phosh.desktop"
installed="$home/.local/bin/openipod-phosh-launch"

# 1. Direct launch: correct mode, exact user Music path, no mutating data.
env -i HOME="$home" WAYLAND_DISPLAY=wayland-0 MOCK_PLAYER_LOG="$root/player.log" \
	"$launcher" "$player"
cat > "$root/expected.log" <<END_EXPECTED
PANEL=1
CONTROLS=0
GDK=wayland
WAYLAND=wayland-0
ARG_0=--platform
ARG_1=wayland
ARG_2=--music-dir
ARG_3=$home/Music
ARG_4=--scale
ARG_5=1
END_EXPECTED
cmp -s "$root/expected.log" "$root/player.log" || fail 'player invocation differs from accepted Phosh mode'
expect_data_intact
printf 'PASS: standalone launcher runs mock player in native Phosh mode\n'

# Missing display, missing binary, or unexpected options fail without running.
rm "$root/player.log"
must_fail env -i HOME="$home" MOCK_PLAYER_LOG="$root/player.log" "$launcher" "$player"
must_fail env -i HOME="$home" WAYLAND_DISPLAY=wayland-0 "$launcher" "$root/missing-player"
must_fail env -i HOME="$home" WAYLAND_DISPLAY=wayland-0 "$launcher" './openipod'
must_fail "$launcher" "$player" extra
[ ! -e "$root/player.log" ] || fail 'invalid launcher invocation ran the player'
printf 'PASS: launcher rejects invalid or non-Wayland invocation\n'

# 2. Install and repeat install; use XDG_CONFIG_HOME with spaces and a
# provided binary path with spaces. No copy of the binary or Music dir.
env HOME="$home" XDG_CONFIG_HOME="$xdg" "$installer" "$player" >/dev/null
[ -x "$installed" ] || fail 'user launcher not installed'
cmp -s "$launcher" "$installed" || fail 'installed user launcher differs from source'
[ -f "$entry" ] || fail 'XDG autostart not installed'
grep -Fxq 'OnlyShowIn=Phosh;' "$entry" || fail 'autostart enabled outside Phosh'
grep -Fxq 'X-OpeniPod-Managed=phosh-autostart-v1' "$entry" || fail 'ownership marker absent'
grep -Fq 'Exec="' "$entry" || fail 'desktop Exec paths are not quoted'
grep -Fq "$player" "$entry" || fail 'autostart does not use chosen player'
# This host's desktop-file-validate does not register Phosh as a standard
# desktop ID. Validate the Exec syntax using a throwaway copy with the sole
# OnlyShowIn identifier changed to an X- extension; keep the installed entry
# strictly Phosh-only.
validate_exec() {
	entry_to_check=$1
	if command -v desktop-file-validate >/dev/null 2>&1; then
		sed 's/^OnlyShowIn=Phosh;$/OnlyShowIn=X-Phosh;/' "$entry_to_check" > "$root/validate-exec.desktop"
		desktop-file-validate "$root/validate-exec.desktop" || fail 'Desktop Entry Exec failed desktop-file-validate'
	fi
}
validate_exec "$entry"
cp "$entry" "$root/entry-original"
env HOME="$home" XDG_CONFIG_HOME="$xdg" "$installer" "$player" >/dev/null
cmp -s "$root/entry-original" "$entry" || fail 'identical reinstall rewrote desktop entry'
env -i HOME="$home" WAYLAND_DISPLAY=wayland-0 MOCK_PLAYER_LOG="$root/player.log" \
	"$installed" "$player"
cmp -s "$root/expected.log" "$root/player.log" || fail 'installed launcher runs different player arguments'
expect_data_intact
printf 'PASS: XDG Phosh-only install/reinstall preserves settings and original binary\n'

# Changing the installed binary path is explicit: require disable/reinstall.
second="$player_dir/second-player"
cp "$player" "$second"
must_fail env HOME="$home" XDG_CONFIG_HOME="$xdg" "$installer" "$second"
cmp -s "$root/entry-original" "$entry" || fail 'changed binary silently overwrote autostart'

# 3. Remove only our .desktop; leave installed launcher/binary and data.
env HOME="$home" XDG_CONFIG_HOME="$xdg" "$remover" >/dev/null
[ ! -e "$entry" ] || fail 'autostart still present after disabling'
[ -x "$installed" ] || fail 'disabling removed installed launcher'
[ -x "$player" ] || fail 'disabling removed user binary'
env HOME="$home" XDG_CONFIG_HOME="$xdg" "$remover" >/dev/null
expect_data_intact
printf 'PASS: disable/repeat disable removes autostart only\n'

# 4. A pre-existing kiosk or custom OpeniPod autostart is an explicit
# conflict. In particular, never turn off/rewrite an existing kiosk entry.
mkdir -p "$xdg/autostart"
cat > "$xdg/autostart/openipod-kiosk.desktop" <<'END_KIOSK'
[Desktop Entry]
Type=Application
Name=OpeniPod kiosk
Exec=/home/custom/openipod-kiosk
END_KIOSK
cp "$xdg/autostart/openipod-kiosk.desktop" "$root/kiosk-original"
must_fail env HOME="$home" XDG_CONFIG_HOME="$xdg" "$installer" "$player"
[ ! -e "$entry" ] || fail 'duplicate active OpeniPod autostart created'
cmp -s "$root/kiosk-original" "$xdg/autostart/openipod-kiosk.desktop" || fail 'kiosk entry changed'
cat > "$xdg/autostart/openipod-kiosk.desktop" <<'END_DISABLED'
[Desktop Entry]
Type=Application
Name=OpeniPod kiosk
Hidden=true
Exec=/home/custom/openipod-kiosk
END_DISABLED
env HOME="$home" XDG_CONFIG_HOME="$xdg" "$installer" "$player" >/dev/null
[ -f "$entry" ] || fail 'disabled kiosk incorrectly prevented opt-in autostart'
env HOME="$home" XDG_CONFIG_HOME="$xdg" "$remover" >/dev/null
printf 'PASS: pre-existing enabled kiosk conflicts; disabled kiosk remains untouched\n'

# 5. Refuse target entries/launchers from other owners and reject symlinks.
printf 'unrelated user desktop\n' > "$entry"
cp "$entry" "$root/unrelated-desktop"
must_fail env HOME="$home" XDG_CONFIG_HOME="$xdg" "$installer" "$player"
must_fail env HOME="$home" XDG_CONFIG_HOME="$xdg" "$remover"
cmp -s "$entry" "$root/unrelated-desktop" || fail 'unrelated desktop modified'
rm "$entry"
rm "$installed"
printf 'unrelated launcher\n' > "$installed"
cp "$installed" "$root/unrelated-launcher"
must_fail env HOME="$home" XDG_CONFIG_HOME="$xdg" "$installer" "$player"
cmp -s "$installed" "$root/unrelated-launcher" || fail 'unrelated launcher modified'
rm "$installed"
ln -s "$root/unrelated-desktop" "$entry"
must_fail env HOME="$home" XDG_CONFIG_HOME="$xdg" "$installer" "$player"
must_fail env HOME="$home" XDG_CONFIG_HOME="$xdg" "$remover"
[ -L "$entry" ] || fail 'symlinked unrelated desktop modified'
rm "$entry"
expect_data_intact
printf 'PASS: unrelated user config and symlink protection\n'

# 6. Refuse relative XDG paths and check ordinary installation uses the
# expected default without any system or user session changes.
must_fail env HOME="$home" XDG_CONFIG_HOME='not/absolute' "$installer" "$player"
must_fail env HOME="$home" XDG_CONFIG_HOME='not/absolute' "$remover"
expect_data_intact
printf 'PASS: explicit config-path validation and zero data modifications\n'

# 7. A renamed custom autostart is a conflict too (not just known kiosk ID).
cat > "$xdg/autostart/custom-music.desktop" <<'END_OTHER'
[Desktop Entry]
Type=Application
Name=Private Music App
Exec=/usr/bin/openipod --platform desktop
END_OTHER
must_fail env HOME="$home" XDG_CONFIG_HOME="$xdg" "$installer" "$player"
[ ! -e "$entry" ] || fail 'custom OpeniPod autostart was duplicated'
[ "$(cat "$xdg/autostart/custom-music.desktop")" = "$(cat <<'END_OTHER'
[Desktop Entry]
Type=Application
Name=Private Music App
Exec=/usr/bin/openipod --platform desktop
END_OTHER
)" ] || fail 'custom autostart was rewritten'
rm "$xdg/autostart/custom-music.desktop"
printf 'PASS: custom-named pre-existing OpeniPod autostart detected\n'

# 8. Symlinked XDG config directory must never cause us to delete a file
# behind an unexpected filesystem redirect.
real_config="$root/real unrelated config"
linked_config="$root/linked config"
mkdir -p "$real_config/autostart"
ln -s "$real_config" "$linked_config"
must_fail env HOME="$home" XDG_CONFIG_HOME="$linked_config" "$installer" "$player"
must_fail env HOME="$home" XDG_CONFIG_HOME="$linked_config" "$remover"
[ ! -e "$real_config/autostart/openipod-phosh.desktop" ] || fail 'symlinked config received an entry'
[ ! -e "$entry" ] || fail 'invalid test left an autostart entry'
expect_data_intact
printf 'PASS: symlinked destination directory rejected by installer and remover\n'

# 9. Installation never fabricates a library or settings tree when absent.
bare_home="$root/bare home"
mkdir -p "$bare_home"
env HOME="$bare_home" "$installer" "$player" >/dev/null
[ ! -e "$bare_home/Music" ] || fail 'installer unexpectedly created Music'
[ ! -e "$bare_home/.config/openipod" ] || fail 'installer unexpectedly created settings'
[ ! -e "$bare_home/Themes" ] || fail 'installer unexpectedly created Themes'
env HOME="$bare_home" "$remover" >/dev/null
printf 'PASS: absent user Music/Settings/Themes remain absent\n'
# 10. Percent signs are meaningful Desktop Entry field codes; a literal
# percent must be doubled, with whitespace still quoted correctly.
percent_home="$root/user 20% home"
percent_xdg="$percent_home/config 75% settings"
percent_player="$player_dir/openipod 50% volume"
mkdir -p "$percent_home"
cp "$player" "$percent_player"
env HOME="$percent_home" XDG_CONFIG_HOME="$percent_xdg" "$installer" "$percent_player" >/dev/null
percent_entry="$percent_xdg/autostart/openipod-phosh.desktop"
[ -f "$percent_entry" ] || fail 'percent-sign desktop entry missing'
if ! grep -Fq '%%' "$percent_entry"; then
	fail 'literal percent was not escaped in Desktop Entry Exec'
fi
if grep '^Exec=' "$percent_entry" | grep -Eq '(^|[^%])%([^%]|$)'; then
	fail 'unescaped percent field code in Desktop Entry Exec'
fi
validate_exec "$percent_entry"
env HOME="$percent_home" XDG_CONFIG_HOME="$percent_xdg" "$remover" >/dev/null
[ ! -e "$percent_entry" ] || fail 'percent-sign entry not disabled'
[ ! -e "$percent_home/Music" ] || fail 'percent-sign install created Music'
[ ! -e "$percent_home/Themes" ] || fail 'percent-sign install created Themes'
printf 'PASS: literal percent in paths with spaces is desktop-escaped and validates\n'

# 11. Reject reserved Desktop Exec characters rather than try to handle
# nested desktop-value/argument quoting. No unrelated data/config is touched.
for forbidden in '$' '\' '"' '`' '
'; do
	bad_player="$player_dir/bad${forbidden}player"
	cp "$player" "$bad_player"
	must_fail env HOME="$home" XDG_CONFIG_HOME="$xdg" "$installer" "$bad_player"
	[ ! -e "$entry" ] || fail 'invalid character created autostart'
	# A bad HOME affects the installed launcher path, not just the player.
	bad_home="$root/bad${forbidden}home"
	mkdir -p "$bad_home"
	must_fail env HOME="$bad_home" "$installer" "$player"
	[ ! -e "$bad_home/.config/autostart/openipod-phosh.desktop" ] || fail 'invalid HOME generated an autostart'
	rm -f "$bad_player"
done
printf 'PASS: reserved Exec characters in player and launcher paths rejected\n'

# 12. Existing destination directories must not be used as link targets.
# ln -T protects against the same directory appearing during link creation.
mkdir "$entry" "$installed"
must_fail env HOME="$home" XDG_CONFIG_HOME="$xdg" "$installer" "$player"
[ -z "$(ls -A "$entry")" ] || fail 'autostart directory received a linked file'
[ -z "$(ls -A "$installed")" ] || fail 'launcher directory received a linked file'
if ln -T -- "$player" "$entry" > "$root/last-out" 2>&1; then
	fail 'ln -T accepted a directory as destination'
fi
[ -z "$(ls -A "$entry")" ] || fail 'ln -T created a file inside directory target'
expect_data_intact
printf 'PASS: directories cannot become hard-link destinations\n'

printf 'All Phosh launcher shell tests passed.\n'
python3 "$script_dir/test-phosh-shade.py"
python3 "$script_dir/test-phosh-player.py"
