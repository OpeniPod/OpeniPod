#!/bin/sh

set -eu

usage() {
	cat >&2 <<'EOF'
Usage: scripts/build-nura-package.sh VERSION [OUTPUT_DIRECTORY]

Build an unsigned native APK package for the current Nura test architecture.
The output directory defaults to the current working directory.
EOF
}

die() {
	printf 'build-nura-package: %s\n' "$*" >&2
	exit 1
}

if [ "$#" -lt 1 ] || [ "$#" -gt 2 ]; then
	usage
	exit 2
fi

version=$1
output_arg=${2-.}
caller_dir=$(pwd -P)

case "$version" in
	''|*/*|*\\*)
		die 'VERSION must be non-empty and must not contain path separators'
		;;
	[0-9]*)
		;;
	*)
		die 'VERSION must start with a digit'
		;;
esac

if printf '%s' "$version" | LC_ALL=C grep '[[:cntrl:]]' >/dev/null 2>&1; then
	die 'VERSION must not contain control characters'
fi

command -v apk >/dev/null 2>&1 || die 'apk-tools v3 is required (apk command not found)'
case "$(apk --version)" in
	'apk-tools 3.'*) ;;
	*) die 'apk-tools v3 with the mkpkg command is required' ;;
esac
apk version -c "$version" >/dev/null 2>&1 || die "invalid APK version: $version"

command -v go >/dev/null 2>&1 || die 'Go is required to build the player'
command -v fakeroot >/dev/null 2>&1 || die 'fakeroot is required to set package ownership to root:root'
apk_arch=$(apk --print-arch) || die 'could not determine APK architecture'
goos=$(go env GOOS)
goarch=$(go env GOARCH)

case "$apk_arch:$goos:$goarch" in
	x86_64:linux:amd64)
		;;
	aarch64:linux:arm64)
		;;
	*)
		die "unsupported or non-native target: apk=$apk_arch go=$goos/$goarch (supported: x86_64/amd64, aarch64/arm64)"
		;;
esac

case "$output_arg" in
	/*) output_dir=$output_arg ;;
	*) output_dir=$caller_dir/$output_arg ;;
esac
mkdir -p "$output_dir"
output_dir=$(CDPATH= cd "$output_dir" && pwd -P)

script_path=$0
case "$script_path" in
	/*) ;;
	*) script_path=$caller_dir/$script_path ;;
esac
script_dir=$(CDPATH= cd "$(dirname "$script_path")" && pwd -P)
repo_root=$(CDPATH= cd "$script_dir/.." && pwd -P)

work_dir=$(mktemp -d "$output_dir/.openipod-package.XXXXXX") || die 'could not create temporary staging directory'
cleanup() {
	rm -rf "$work_dir"
}
trap cleanup 0
trap 'exit 1' HUP INT TERM

package_root=$work_dir/root
mkdir -p \
	"$package_root/usr/bin" \
	"$package_root/usr/libexec/openipod" \
	"$package_root/usr/lib/systemd/system" \
	"$package_root/usr/share/licenses/openipod" \
	"$package_root/usr/share/wayland-sessions"

cd "$repo_root"
CGO_ENABLED=1 go build -trimpath -buildvcs=false \
	-o "$package_root/usr/bin/openipod" ./cmd/player
install -m 755 scripts/nura-kiosk-launch.sh \
	"$package_root/usr/libexec/openipod/kiosk-launch"
install -m 755 deploy/nura/openipod-session \
	"$package_root/usr/bin/openipod-session"
install -m 644 deploy/nura/openipod.desktop \
	"$package_root/usr/share/wayland-sessions/openipod.desktop"
install -m 644 deploy/nura/openipod-system@.service \
	"$package_root/usr/lib/systemd/system/openipod-system@.service"
install -m 644 LICENSE \
	"$package_root/usr/share/licenses/openipod/LICENSE"

temporary_apk=$work_dir/openipod.apk
fakeroot sh -c '
	chown -R root:root "$1" || exit
	shift
	exec apk mkpkg "$@"
' sh "$package_root" \
	--info 'name:openipod' \
	--info "version:$version" \
	--info "arch:$apk_arch" \
	--info 'description:Minimal music player session for Nura' \
	--info 'url:https://github.com/OpeniPod/OpeniPod' \
	--info 'license:MIT' \
	--info 'depends:alsa-lib dbus kwin pulseaudio-utils wmctrl xwayland xauth' \
	--files "$package_root" \
	--xattrs=no \
	--output "$temporary_apk"

final_apk=$output_dir/openipod-$version-$apk_arch.apk
[ ! -d "$final_apk" ] || die "output package path is a directory: $final_apk"
mv -fT "$temporary_apk" "$final_apk"
printf 'Created %s\n' "$final_apk"
