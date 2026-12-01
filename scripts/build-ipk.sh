#!/bin/sh
# Build Entware .ipk packages for Keenetic (mipsel-3.4_kn, armv7-3.2, aarch64-3.10).
# Output goes to /tmp/qwdtt-ipk (or $OUTDIR). Binaries and .ipk are never committed.
#
# Entware / OpenWrt opkg does NOT accept a Debian `ar` archive. The .ipk must be
# a gzip-compressed GNU/ustar tar containing:
#   ./debian-binary  ./data.tar.gz  ./control.tar.gz
# (same layout as packages on https://bin.entware.net/). Inner tarballs use the
# same format, numeric 0:0 owners, no pax headers, paths starting with ./.
# Never emit empty control fields (Depends:, Conflicts:, …): Entware opkg
# on Keenetic segfaults in parseDepends() when the value is empty.
set -eu

ROOT=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
OUTDIR=${OUTDIR:-/tmp/qwdtt-ipk}
VERSION=${VERSION:-0.3.2}
PKGVER=${PKGVER:-${VERSION}-1}
WORKDIR=${WORKDIR:-/tmp/qwdtt-ipk-build}

export CGO_ENABLED=0

die() { echo "build-ipk: $*" >&2; exit 1; }

need() { command -v "$1" >/dev/null 2>&1 || die "missing tool: $1"; }
need go
need tar
need gzip
need sha256sum
need file

# GNU tar flags that match official Entware ipk members (magic "ustar  ").
TAR_FMT="--format=gnu --owner=0 --group=0 --numeric-owner"

mkdir -p "$OUTDIR" "$WORKDIR"
rm -rf "$WORKDIR"/*
# do not wipe OUTDIR entirely if the caller keeps other files; replace our products
rm -f "$OUTDIR"/qwdtt-router_*.ipk "$OUTDIR"/SHA256SUMS

# Make a gzip GNU tar of the named members, with ./ prefixes like official ipk.
pack_gnu_gz() {
	_dir=$1
	_out=$2
	shift 2
	# shellcheck disable=SC2086
	tar $TAR_FMT -C "$_dir" -czf "$_out" "$@"
}

verify_ipk() {
	_ipk=$1
	_desc=$(file "$_ipk")
	printf '%s\n' "$_desc" | grep -qi 'gzip compressed' || die "$_ipk is not gzip compressed (Entware opkg needs a tar.gz ipk); got: $_desc"
	printf '%s\n' "$_desc" | grep -qi 'ar archive' && die "$_ipk is an ar archive; Entware opkg rejects that (pkg_init_from_file: Malformed package file)"

	_list=$(tar -tzf "$_ipk") || die "$_ipk is not a valid gzip tar"
	for _m in ./debian-binary ./data.tar.gz ./control.tar.gz; do
		printf '%s\n' "$_list" | grep -qx "$_m" || die "$_ipk missing $_m; contents:\n$_list"
	done
	_extra=$(printf '%s\n' "$_list" | grep -v -e '^\./debian-binary$' -e '^\./data.tar.gz$' -e '^\./control.tar.gz$' -e '^\./$' || true)
	if [ -n "$_extra" ]; then
		die "$_ipk has unexpected members:\n$_extra"
	fi

	_chk=$WORKDIR/verify-$(basename "$_ipk")
	rm -rf "$_chk"
	mkdir -p "$_chk"
	tar -xzf "$_ipk" -C "$_chk"
	[ -f "$_chk/debian-binary" ] || die "$_ipk: debian-binary not extracted as ./debian-binary"
	grep -qx '2.0' "$_chk/debian-binary" || die "$_ipk: debian-binary is not 2.0"

	echo "--- control.tar.gz ---"
	tar -tvzf "$_chk/control.tar.gz"
	_ctl=$WORKDIR/control-extracted
	tar -xzOf "$_chk/control.tar.gz" ./control > "$_ctl" || die "$_ipk: cannot extract ./control"
	grep -q '^Package: qwdtt-router' "$_ctl" || die "$_ipk: control missing Package"
	grep -q '^Installed-Size: [1-9]' "$_ctl" || die "$_ipk: control missing Installed-Size"
	if grep -E '^[A-Za-z0-9._-]+:[[:space:]]*$' "$_ctl" >/dev/null; then
		die "$_ipk: control has an empty field (would segfault Entware opkg):\n$(cat "$_ctl")"
	fi
	if grep -q '^Depends:[[:space:]]*$' "$_ctl"; then
		die "$_ipk: empty Depends: would segfault Entware opkg"
	fi
	# Pax extended headers would show as type x/g or ./PaxHeaders*
	if tar -tvzf "$_chk/control.tar.gz" | grep -q 'PaxHeader'; then
		die "$_ipk: control.tar.gz contains pax headers (opkg may reject them)"
	fi

	echo "--- data.tar.gz ---"
	tar -tvzf "$_chk/data.tar.gz"
	if tar -tvzf "$_chk/data.tar.gz" | grep -q 'PaxHeader'; then
		die "$_ipk: data.tar.gz contains pax headers (opkg may reject them)"
	fi
	# Payload must live under ./opt only (plus the root ./ entry).
	_bad=$(tar -tzf "$_chk/data.tar.gz" | grep -v -e '^\./$' -e '^\./opt$' -e '^\./opt/' || true)
	if [ -n "$_bad" ]; then
		die "$_ipk: data.tar.gz escapes /opt:\n$_bad"
	fi
	tar -tzf "$_chk/data.tar.gz" | grep -qx './opt/sbin/qwdtt-router' || die "$_ipk: missing ./opt/sbin/qwdtt-router"
	tar -tzf "$_chk/data.tar.gz" | grep -qx './opt/etc/init.d/S99qwdtt-router' || die "$_ipk: missing S99qwdtt-router"
	tar -tzf "$_chk/data.tar.gz" | grep -qx './opt/bin/qwdtt-menu' || die "$_ipk: missing ./opt/bin/qwdtt-menu"
	rm -rf "$_chk"
}

build_one() {
	goos=$1
	goarch=$2
	extra=$3
	entware_arch=$4
	suffix=$5

	echo "======= $entware_arch ($goos/$goarch $extra) ======="
	bin="$WORKDIR/qwdtt-router-$suffix"
	eval "$extra"
	export GOOS=$goos GOARCH=$goarch
	# shellcheck disable=SC2086
	go build -trimpath -ldflags="-s -w -X main.version=$VERSION" -o "$bin" "$ROOT/cmd/qwdtt-router"
	file "$bin"
	unset GOOS GOARCH GOMIPS GOARM

	stage="$WORKDIR/stage-$suffix"
	rm -rf "$stage"
	mkdir -p "$stage/opt/sbin" \
		"$stage/opt/bin" \
		"$stage/opt/etc/init.d" \
		"$stage/opt/etc/ndm/netfilter.d" \
		"$stage/opt/etc/qwdtt-router" \
		"$stage/opt/var/log" \
		"$stage/opt/var/run"

	install -m 0755 "$bin" "$stage/opt/sbin/qwdtt-router"
	install -m 0755 "$ROOT/platforms/keenetic/S99qwdtt-router" "$stage/opt/etc/init.d/S99qwdtt-router"
	install -m 0755 "$ROOT/platforms/keenetic/100-qwdtt-router.sh" "$stage/opt/etc/ndm/netfilter.d/100-qwdtt-router.sh"
	install -m 0755 "$ROOT/scripts/qwdtt-menu.sh" "$stage/opt/bin/qwdtt-menu"

	# Safety: payload must not contain paths outside /opt
	if find "$stage" -mindepth 1 -maxdepth 1 ! -name opt | grep -q .; then
		die "payload escapes /opt"
	fi

	ctrl="$WORKDIR/control-$suffix"
	rm -rf "$ctrl"
	mkdir -p "$ctrl"
	# Installed-Size is the unpacked payload size (same convention as official Entware).
	installed_size=$(du -sb "$stage" | awk '{print $1}')
	[ -n "$installed_size" ] && [ "$installed_size" -gt 0 ] || die "could not compute Installed-Size"
	sed -e "s/@@VERSION@@/$PKGVER/g" -e "s/@@ARCH@@/$entware_arch/g" \
		-e "s/@@INSTALLED_SIZE@@/$installed_size/g" \
		"$ROOT/packaging/entware/control.in" > "$ctrl/control"
	# Entware opkg (including the 2022 mipselsf-k3.4 build) segfaults in
	# parseDepends()/djb2_hash() when a control field has an empty value,
	# e.g. a lone "Depends: " line. Refuse to ship such a package.
	if grep -E '^[A-Za-z0-9._-]+:[[:space:]]*$' "$ctrl/control" >/dev/null; then
		die "control has an empty field (Entware opkg segfaults on this):\n$(cat "$ctrl/control")"
	fi
	if grep -q '@@' "$ctrl/control"; then
		die "unsubstituted placeholder left in control"
	fi
	cp "$ROOT/packaging/entware/conffiles" "$ctrl/conffiles"
	install -m 0755 "$ROOT/packaging/entware/preinst" "$ctrl/preinst"
	install -m 0755 "$ROOT/packaging/entware/postinst" "$ctrl/postinst"
	install -m 0755 "$ROOT/packaging/entware/prerm" "$ctrl/prerm"
	install -m 0755 "$ROOT/packaging/entware/postrm" "$ctrl/postrm"

	pkgdir="$WORKDIR/pkg-$suffix"
	rm -rf "$pkgdir"
	mkdir -p "$pkgdir"
	printf '2.0\n' > "$pkgdir/debian-binary"

	# Inner tarballs: include the ./ directory entry, numeric 0:0, GNU format.
	pack_gnu_gz "$ctrl" "$pkgdir/control.tar.gz" .
	pack_gnu_gz "$stage" "$pkgdir/data.tar.gz" .

	ipk="$OUTDIR/qwdtt-router_${PKGVER}_${entware_arch}.ipk"
	# Outer format: gzip GNU tar, NOT ar. Member order matches official Entware ipk.
	rm -f "$ipk"
	pack_gnu_gz "$pkgdir" "$ipk" ./debian-binary ./data.tar.gz ./control.tar.gz

	echo "wrote $ipk"
	file "$ipk"
	echo "--- outer tar ---"
	tar -tvzf "$ipk"
	echo "--- control ---"
	tar -xzOf "$pkgdir/control.tar.gz" ./control
	verify_ipk "$ipk"
}

# The three required Entware architectures:
build_one linux mipsle "export GOMIPS=softfloat" "mipsel-3.4_kn" "mipsle"
build_one linux arm "export GOARM=7" "armv7-3.2" "armv7"
build_one linux arm64 "" "aarch64-3.10" "arm64"


( cd "$OUTDIR" && sha256sum qwdtt-router_*.ipk > SHA256SUMS )
echo "======= SHA256 ======="
cat "$OUTDIR/SHA256SUMS"
ls -l "$OUTDIR"
