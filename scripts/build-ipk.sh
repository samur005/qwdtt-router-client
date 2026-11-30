#!/bin/sh
# Build Entware .ipk packages for Keenetic (mipsel-3.4_kn, armv7-3.2, aarch64-3.10).
# Output goes to /tmp/qwdtt-ipk (or $OUTDIR). Binaries and .ipk are never committed.
set -eu

ROOT=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
OUTDIR=${OUTDIR:-/tmp/qwdtt-ipk}
VERSION=${VERSION:-0.3.0}
PKGVER=${PKGVER:-${VERSION}-1}
WORKDIR=${WORKDIR:-/tmp/qwdtt-ipk-build}

export CGO_ENABLED=0

die() { echo "build-ipk: $*" >&2; exit 1; }

need() { command -v "$1" >/dev/null 2>&1 || die "missing tool: $1"; }
need go
need ar
need tar
need gzip
need sha256sum
need file

mkdir -p "$OUTDIR" "$WORKDIR"
rm -rf "$WORKDIR"/*
# do not wipe OUTDIR entirely if the caller keeps other files; replace our products
rm -f "$OUTDIR"/qwdtt-router_*.ipk "$OUTDIR"/SHA256SUMS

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
		"$stage/opt/etc/init.d" \
		"$stage/opt/etc/ndm/netfilter.d" \
		"$stage/opt/etc/qwdtt-router" \
		"$stage/opt/var/log" \
		"$stage/opt/var/run"

	install -m 0755 "$bin" "$stage/opt/sbin/qwdtt-router"
	install -m 0755 "$ROOT/platforms/keenetic/S99qwdtt-router" "$stage/opt/etc/init.d/S99qwdtt-router"
	install -m 0755 "$ROOT/platforms/keenetic/100-qwdtt-router.sh" "$stage/opt/etc/ndm/netfilter.d/100-qwdtt-router.sh"

	# Safety: payload must not contain paths outside /opt
	if find "$stage" -mindepth 1 -maxdepth 1 ! -name opt | grep -q .; then
		die "payload escapes /opt"
	fi

	ctrl="$WORKDIR/control-$suffix"
	rm -rf "$ctrl"
	mkdir -p "$ctrl"
	sed -e "s/@@VERSION@@/$PKGVER/g" -e "s/@@ARCH@@/$entware_arch/g" \
		"$ROOT/packaging/entware/control.in" > "$ctrl/control"
	cp "$ROOT/packaging/entware/conffiles" "$ctrl/conffiles"
	install -m 0755 "$ROOT/packaging/entware/preinst" "$ctrl/preinst"
	install -m 0755 "$ROOT/packaging/entware/postinst" "$ctrl/postinst"
	install -m 0755 "$ROOT/packaging/entware/prerm" "$ctrl/prerm"
	install -m 0755 "$ROOT/packaging/entware/postrm" "$ctrl/postrm"

	pkgdir="$WORKDIR/pkg-$suffix"
	rm -rf "$pkgdir"
	mkdir -p "$pkgdir"
	printf '2.0\n' > "$pkgdir/debian-binary"

	# GNU tar, numeric owners, root paths as ./opt and ./control
	tar --owner=0 --group=0 --numeric-owner -C "$ctrl" -czf "$pkgdir/control.tar.gz" .
	tar --owner=0 --group=0 --numeric-owner -C "$stage" -czf "$pkgdir/data.tar.gz" ./opt

	ipk="$OUTDIR/qwdtt-router_${PKGVER}_${entware_arch}.ipk"
	# opkg expects an ar archive with debian-binary, control.tar.gz, data.tar.gz in that order
	rm -f "$ipk"
	( cd "$pkgdir" && ar rc "$ipk" debian-binary control.tar.gz data.tar.gz )

	echo "wrote $ipk"
	ar t "$ipk"
	# structural check
	ar p "$ipk" debian-binary | grep -qx '2.0' || die "debian-binary is not 2.0"
	# list payload
	echo "--- data.tar.gz ---"
	tar -tzf "$pkgdir/data.tar.gz"
	echo "--- control ---"
	tar -xzOf "$pkgdir/control.tar.gz" ./control
}

# The three required Entware architectures:
build_one linux mipsle "export GOMIPS=softfloat" "mipsel-3.4_kn" "mipsle"
build_one linux arm "export GOARM=7" "armv7-3.2" "armv7"
build_one linux arm64 "" "aarch64-3.10" "arm64"


( cd "$OUTDIR" && sha256sum qwdtt-router_*.ipk > SHA256SUMS )
echo "======= SHA256 ======="
cat "$OUTDIR/SHA256SUMS"
ls -l "$OUTDIR"
