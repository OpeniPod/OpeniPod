#!/bin/sh

set -eu

usage() {
	cat >&2 <<'EOF'
Usage: scripts/build-nura-package.sh [--arm64-pmbootstrap WORK_DIRECTORY] VERSION [OUTPUT_DIRECTORY]

Build an unsigned native APK package for the current Nura test architecture.
The output directory defaults to the current working directory.
The optional ARM64 cross-build mode uses an existing pmbootstrap device
sysroot and native chroot, without modifying either.
EOF
}

die() {
	printf 'build-nura-package: %s\n' "$*" >&2
	exit 1
}

cross=
if [ "${1-}" = --arm64-pmbootstrap ]; then
	[ "$#" -ge 3 ] || die 'missing pmbootstrap work directory or version'
	cross=$(CDPATH= cd "$2" && pwd -P) || die 'invalid pmbootstrap work directory'
	shift 2
fi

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

command -v go >/dev/null 2>&1 || die 'Go is required to build the player'
if [ -n "$cross" ]; then
	[ "$(uname -m)" = x86_64 ] || die 'cross-build requires an x86_64 Linux host'
	for tool in clang pkg-config readelf unshare; do
		command -v "$tool" >/dev/null 2>&1 || die "$tool is required for cross-build"
	done
	unshare --user --map-root-user true || die 'cross-build requires unprivileged user namespaces for APK ownership'
	sysroot=$cross/chroot_rootfs_qcom-msm89x7
	native=$cross/chroot_native
	for input in "$sysroot/usr/include/alsa/asoundlib.h" "$sysroot/usr/lib/pkgconfig/alsa.pc" \
		"$sysroot/usr/lib/crt1.o" "$sysroot/usr/lib/libasound.so" \
		"$sysroot/usr/lib/ld-musl-aarch64.so.1" "$sysroot/usr/bin/ld" \
		"$native/usr/bin/qemu-aarch64" "$native/lib/ld-musl-x86_64.so.1" "$native/sbin/apk"; do
		[ -r "$input" ] || die "missing cross-build input: $input"
	done
	export NURA_SYSROOT="$sysroot" NURA_NATIVE="$native"
	apk_arch=aarch64
else
	command -v fakeroot >/dev/null 2>&1 || die 'fakeroot is required to set package ownership to root:root'
	command -v apk >/dev/null 2>&1 || die 'apk-tools v3 is required (apk command not found)'
	apk_arch=$(apk --print-arch) || die 'could not determine APK architecture'
	goos=$(go env GOOS)
	goarch=$(go env GOARCH)
	case "$apk_arch:$goos:$goarch" in
		x86_64:linux:amd64|aarch64:linux:arm64) ;;
		*) die "unsupported or non-native target: apk=$apk_arch go=$goos/$goarch" ;;
	esac
fi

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

if [ -n "$cross" ]; then
	# Keep the host-side compiler and APK wrappers private to this build.
	# Pass the toolchain flags through a wrapper rather than a shell command string.
	cat > "$work_dir/arm64-ld" <<'EOF'
#!/bin/sh
exec "$NURA_NATIVE/usr/bin/qemu-aarch64" -L "$NURA_SYSROOT" "$NURA_SYSROOT/usr/bin/ld" "$@"
EOF
	cat > "$work_dir/arm64-cc" <<'EOF'
#!/bin/sh
exec clang --target=aarch64-alpine-linux-musl --sysroot="$NURA_SYSROOT" \
	--gcc-toolchain="$NURA_SYSROOT/usr" --ld-path="$NURA_LINKER" -Qunused-arguments "$@"
EOF
	cat > "$work_dir/apk" <<'EOF'
#!/bin/sh
exec "$NURA_NATIVE/lib/ld-musl-x86_64.so.1" \
	--library-path "$NURA_NATIVE/lib:$NURA_NATIVE/usr/lib" "$NURA_NATIVE/sbin/apk" "$@"
EOF
	chmod 755 "$work_dir/arm64-ld" "$work_dir/arm64-cc" "$work_dir/apk"
	export NURA_LINKER="$work_dir/arm64-ld"
	export PATH="$work_dir:$PATH"
fi
case "$(apk --version)" in
	'apk-tools 3.'*) ;;
	*) die 'apk-tools v3 with the mkpkg command is required' ;;
esac
apk version -c "$version" >/dev/null 2>&1 || die "invalid APK version: $version"

package_root=$work_dir/root
umask 022
mkdir -p \
	"$package_root/usr/bin" \
	"$package_root/usr/libexec/openipod" \
	"$package_root/usr/lib/systemd/system" \
	"$package_root/usr/share/licenses/openipod" \
	"$package_root/usr/share/wayland-sessions"

cd "$repo_root"
if [ -n "$cross" ]; then
	GOOS=linux GOARCH=arm64 CGO_ENABLED=1 CC=arm64-cc \
		PKG_CONFIG_SYSROOT_DIR="$sysroot" PKG_CONFIG_LIBDIR="$sysroot/usr/lib/pkgconfig" \
		PKG_CONFIG_PATH= go build -trimpath -buildvcs=false \
		-o "$package_root/usr/bin/openipod" ./cmd/player
	LC_ALL=C readelf -h "$package_root/usr/bin/openipod" | grep -q 'Machine:.*AArch64' ||
		die 'cross-build did not produce an AArch64 executable'
	LC_ALL=C readelf -l "$package_root/usr/bin/openipod" | grep -q '/lib/ld-musl-aarch64.so.1' ||
		die 'cross-build did not produce a musl executable'
else
	CGO_ENABLED=1 go build -trimpath -buildvcs=false \
		-o "$package_root/usr/bin/openipod" ./cmd/player
fi
install -m 755 scripts/nura-kiosk-launch.sh \
	"$package_root/usr/libexec/openipod/kiosk-launch"
# Ship the optional user-session helpers without enabling them.
for helper in openipod-phosh-launch.sh install-phosh-autostart.sh remove-phosh-autostart.sh \
	phosh-player.py build-phosh-shade.py openipod-wifi.py; do
	install -m 755 "scripts/$helper" "$package_root/usr/libexec/openipod/$helper"
done
install -m 644 deploy/nura/phosh-panel.c deploy/nura/openipod-system-phosh.conf \
	"$package_root/usr/libexec/openipod/"
install -m 755 deploy/nura/openipod-session \
	"$package_root/usr/bin/openipod-session"
install -m 644 deploy/nura/openipod.desktop \
	"$package_root/usr/share/wayland-sessions/openipod.desktop"
install -m 644 deploy/nura/openipod-system@.service \
	"$package_root/usr/lib/systemd/system/openipod-system@.service"
install -m 644 LICENSE \
	"$package_root/usr/share/licenses/openipod/LICENSE"

# Normalize all staging modes; native and cross builds share the manifest.
chmod 755 "$package_root/usr/bin/openipod"
# With a fixed source revision and toolchain, normalize timestamps as well.
if [ -n "${SOURCE_DATE_EPOCH-}" ]; then
	case "$SOURCE_DATE_EPOCH" in
		*[!0-9]*) die 'SOURCE_DATE_EPOCH must be an integer' ;;
	esac
	find "$package_root" -exec touch -h -d "@$SOURCE_DATE_EPOCH" {} +
fi
temporary_apk=$work_dir/openipod.apk
if [ -n "$cross" ]; then
	# glibc fakeroot cannot intercept the musl APK executable. A private
	# user namespace maps the staging owner to root without sudo.
	set -- unshare --user --map-root-user
else
	set -- fakeroot
fi
"$@" sh -c '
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
(
	cd "$output_dir"
	sha256sum "$(basename "$final_apk")" > "$(basename "$final_apk").sha256"
)
printf 'Created %s\n' "$final_apk"
