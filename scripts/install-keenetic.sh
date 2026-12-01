#!/bin/sh
# install-keenetic.sh — one-line installer for KeeneticOS + Entware.
#
# On the router:
#   curl -fsSL https://raw.githubusercontent.com/samur005/qwdtt-router-client/main/scripts/install-keenetic.sh | sh
#
# Optional environment:
#   QWDTT_VERSION   tag or semver (e.g. 0.3.1 or v0.3.1); default: latest GitHub release
#   QWDTT_BIND      persist as /opt/etc/qwdtt-router/service.env (e.g. 192.168.10.1:8787)
#   QWDTT_ARCH      override detected Entware arch (mipsel-3.4_kn, armv7-3.2, aarch64-3.10)
#   QWDTT_REPO      GitHub repo (default samur005/qwdtt-router-client)
#
# The body lives in a function so `curl | sh` can parse the whole script
# before any command runs (stdin must not be consumed mid-parse).

set -eu

install_qwdtt_router() {
	REPO=${QWDTT_REPO:-samur005/qwdtt-router-client}
	RELEASES_LATEST=https://github.com/${REPO}/releases/latest
	RELEASES_API=https://api.github.com/repos/${REPO}/releases/latest
	RELEASES_DL=https://github.com/${REPO}/releases/download
	RAW_BASE=https://raw.githubusercontent.com/${REPO}/main
	MIN_KIB=32768
	PATH=/opt/bin:/opt/sbin:/bin:/usr/bin:/sbin:/usr/sbin
	export PATH

	WORKDIR=""
	INIT_UPDATED=0
	PKG_ARCH=""
	TAG=""
	VER=""
	PKG_FILE=""
	UI_URL=""
	BIND_VALUE=""

	log() { printf 'qwdtt-router: %s\n' "$*"; }
	die() { printf 'qwdtt-router: %s\n' "$*" >&2; exit 1; }

	cleanup() {
		if [ -n "$WORKDIR" ] && [ -d "$WORKDIR" ]; then
			rm -rf "$WORKDIR"
		fi
	}
	trap cleanup EXIT INT TERM

	have() { command -v "$1" >/dev/null 2>&1; }

	# Returns 0 on success, 1 on failure (does not exit).
	try_download() {
		_url=$1
		_dest=$2
		if have curl; then
			curl -fsSL -o "$_dest" "$_url" </dev/null || return 1
		elif have wget; then
			wget -q -O "$_dest" "$_url" </dev/null || return 1
		else
			return 1
		fi
		[ -s "$_dest" ] || return 1
		return 0
	}

	download() {
		_url=$1
		_dest=$2
		if ! have curl && ! have wget; then
			die "need curl or wget to download $_url"
		fi
		try_download "$_url" "$_dest" || die "download failed: $_url"
	}

	# --- preflight: Entware only, never write to / -------------------------
	[ -d /opt ] || die "/opt is missing; install and mount Entware first"
	[ -x /opt/bin/opkg ] || die "/opt/bin/opkg not found; this installer is for Keenetic Entware"

	opt_df=$(df -Pk /opt 2>/dev/null | awk 'NR==2 {print $4}')
	if [ -n "$opt_df" ] && [ "$opt_df" -lt "$MIN_KIB" ]; then
		die "not enough free space on /opt (need 32 MiB, have ${opt_df} KiB)"
	fi

	mkdir -p /opt/tmp
	WORKDIR=/opt/tmp/qwdtt-install.$$
	rm -rf "$WORKDIR"
	mkdir -p "$WORKDIR"

	# --- architecture ------------------------------------------------------
	if [ -n "${QWDTT_ARCH:-}" ]; then
		case "$QWDTT_ARCH" in
			mipsel-3.4_kn|mipsel-3.4) PKG_ARCH=mipsel-3.4_kn ;;
			armv7-3.2|armv7-3.2_kn) PKG_ARCH=armv7-3.2 ;;
			aarch64-3.10|aarch64-3.10_kn) PKG_ARCH=aarch64-3.10 ;;
			*) die "QWDTT_ARCH=$QWDTT_ARCH is not supported (use mipsel-3.4_kn, armv7-3.2, or aarch64-3.10)" ;;
		esac
		log "architecture override: $PKG_ARCH"
	else
		arch_out=$(/opt/bin/opkg print-architecture 2>/dev/null || true)
		[ -n "$arch_out" ] || die "opkg print-architecture returned nothing"
		printf '%s\n' "$arch_out" > "$WORKDIR/opkg-arch.txt"
		got_mipsel=0
		got_armv7=0
		got_arm64=0
		while read -r f1 f2 f3 _ || [ -n "${f1:-}" ]; do
			[ -n "${f1:-}" ] || continue
			for name in "$f1" "$f2" "$f3"; do
				[ -n "$name" ] || continue
				case "$name" in
					mipsel-3.4_kn|mipsel-3.4) got_mipsel=1 ;;
					armv7-3.2|armv7-3.2_kn) got_armv7=1 ;;
					aarch64-3.10|aarch64-3.10_kn) got_arm64=1 ;;
				esac
			done
		done < "$WORKDIR/opkg-arch.txt"
		n=$((got_mipsel + got_armv7 + got_arm64))
		if [ "$n" -eq 0 ] || [ "$n" -gt 1 ]; then
			if [ "$n" -gt 1 ]; then
				printf 'qwdtt-router: ambiguous architecture from opkg print-architecture.\n' >&2
			else
				printf 'qwdtt-router: this device architecture is not supported.\n' >&2
			fi
			printf 'qwdtt-router: need one of: mipsel-3.4_kn, armv7-3.2, aarch64-3.10 (or their _kn aliases).\n' >&2
			printf 'qwdtt-router: opkg print-architecture:\n%s\n' "$arch_out" >&2
			exit 1
		fi
		if [ "$got_mipsel" -eq 1 ]; then
			PKG_ARCH=mipsel-3.4_kn
		elif [ "$got_armv7" -eq 1 ]; then
			PKG_ARCH=armv7-3.2
		else
			PKG_ARCH=aarch64-3.10
		fi
		log "detected architecture: $PKG_ARCH"
	fi

	# --- release version ---------------------------------------------------
	raw_ver=${QWDTT_VERSION:-}
	tag=""
	if [ -n "$raw_ver" ] && [ "$raw_ver" != "latest" ]; then
		tag=$raw_ver
	else
		if have curl; then
			hdrs=$(curl -fsSI "$RELEASES_LATEST" </dev/null 2>/dev/null || true)
			tag=$(printf '%s\n' "$hdrs" | tr -d '\r' | sed -n 's/^[Ll]ocation:[[:space:]]*//p' | sed -n 's|.*/tag/\([^/[:space:]]*\)|\1|p' | tail -n 1)
			if [ -z "$tag" ]; then
				body=$(curl -fsSL "$RELEASES_API" </dev/null 2>/dev/null || true)
				tag=$(printf '%s\n' "$body" | sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n 1)
			fi
		elif have wget; then
			body=$(wget -q -O - "$RELEASES_API" </dev/null 2>/dev/null || true)
			tag=$(printf '%s\n' "$body" | sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n 1)
			if [ -z "$tag" ]; then
				html=$(wget -q -O - "$RELEASES_LATEST" </dev/null 2>/dev/null || true)
				tag=$(printf '%s\n' "$html" | tr '"' '\n' | sed -n 's|.*/releases/tag/\(v[0-9][^/[:space:]]*\)|\1|p' | head -n 1)
			fi
		fi
		if [ -z "$tag" ]; then
			tag=v0.3.1
			log "could not detect the latest release; falling back to $tag (set QWDTT_VERSION to override)"
		fi
	fi

	# Normalise and reject anything that does not look like a release tag.
	case "$tag" in
		v[0-9]*) ;;
		[0-9]*) tag=v$tag ;;
		*) die "refusing unexpected version value: $tag (set QWDTT_VERSION=0.3.1)" ;;
	esac
	VER=${tag#v}
	case "$VER" in
		*[!0-9A-Za-z.+-]*) die "refusing unexpected version value: $tag" ;;
		"") die "empty version" ;;
	esac
	TAG=v$VER
	log "release: $TAG"

	# --- download and verify ----------------------------------------------
	sums_url=$RELEASES_DL/$TAG/SHA256SUMS
	download "$sums_url" "$WORKDIR/SHA256SUMS"
	# Pick the exact filename for this arch (revision suffix may vary).
	PKG_FILE=$(sed -n "s/.*[ *]\(qwdtt-router_[^ ]*_$(printf '%s' "$PKG_ARCH" | sed 's/[. ]/\\&/g')\\.ipk\)\$/\1/p" "$WORKDIR/SHA256SUMS" | head -n 1)
	if [ -z "$PKG_FILE" ]; then
		printf 'qwdtt-router: no package for %s in SHA256SUMS of %s\n' "$PKG_ARCH" "$TAG" >&2
		cat "$WORKDIR/SHA256SUMS" >&2
		exit 1
	fi
	# Prefer the two-space text checksum line, then GNU binary (" *") form.
	sum_line=$(grep "  $PKG_FILE\$" "$WORKDIR/SHA256SUMS" || true)
	if [ -z "$sum_line" ]; then
		sum_line=$(grep " \*$PKG_FILE\$" "$WORKDIR/SHA256SUMS" || true)
	fi
	[ -n "$sum_line" ] || die "no SHA256 line for $PKG_FILE in SHA256SUMS"

	have sha256sum || die "sha256sum is missing (BusyBox or Entware coreutils-sha256sum)"

	download "$RELEASES_DL/$TAG/$PKG_FILE" "$WORKDIR/$PKG_FILE"
	# BusyBox sha256sum has no --ignore-missing; check only our file.
	# Must run in the directory that holds the package.
	(
		cd "$WORKDIR" || exit 1
		printf '%s\n' "$sum_line" | sha256sum -c -
	) || die "SHA256 mismatch for $PKG_FILE"

	# --- install / upgrade -------------------------------------------------
	log "installing $PKG_FILE"
	# --force-reinstall covers first install and upgrade over the same version.
	if ! /opt/bin/opkg install --force-reinstall "$WORKDIR/$PKG_FILE" </dev/null; then
		/opt/bin/opkg install "$WORKDIR/$PKG_FILE" </dev/null || die "opkg install failed"
	fi

	mkdir -p /opt/etc/qwdtt-router
	chmod 750 /opt/etc/qwdtt-router 2>/dev/null || true

	# v0.3.0 ipk still ships the init script without service.env / reset-password.
	# Replace it with the current copy from main so both work immediately.
	init_dest=/opt/etc/init.d/S99qwdtt-router
	init_tmp=$WORKDIR/S99qwdtt-router
	if try_download "$RAW_BASE/platforms/keenetic/S99qwdtt-router" "$init_tmp"; then
		if grep -q reset-password "$init_tmp" && grep -q service.env "$init_tmp" && sh -n "$init_tmp"; then
			cp "$init_tmp" "$init_dest"
			chmod 755 "$init_dest"
			INIT_UPDATED=1
			log "updated $init_dest (service.env + reset-password)"
		else
			log "downloaded init script failed checks; leaving the packaged copy in place"
		fi
	else
		log "could not download the current S99qwdtt-router; leaving the packaged copy in place"
	fi

	# Interactive menu: always install/update /opt/bin/qwdtt-menu (also in 0.3.1+ ipk).
	mkdir -p /opt/bin
	menu_dest=/opt/bin/qwdtt-menu
	menu_tmp=$WORKDIR/qwdtt-menu.sh
	if try_download "$RAW_BASE/scripts/qwdtt-menu.sh" "$menu_tmp"; then
		if grep -q qwdtt_menu_main "$menu_tmp" && sh -n "$menu_tmp"; then
			cp "$menu_tmp" "$menu_dest"
			chmod 755 "$menu_dest"
			log "installed $menu_dest"
		else
			log "downloaded qwdtt-menu.sh failed checks; skipped"
		fi
	else
		log "could not download qwdtt-menu.sh (you can install it later from the repo)"
	fi

	# --- persistent bind ---------------------------------------------------
	envfile=/opt/etc/qwdtt-router/service.env
	user_bind=${QWDTT_BIND:-}
	if [ -n "$user_bind" ] && [ ! -f "$envfile" ]; then
		printf '# Written by install-keenetic.sh. Sourced by S99qwdtt-router.\nQWDTT_BIND=%s\n' "$user_bind" > "$envfile"
		chmod 600 "$envfile" 2>/dev/null || true
		log "wrote $envfile (QWDTT_BIND=$user_bind)"
	elif [ ! -f "$envfile" ]; then
		br0_ip=$(ip -4 addr show dev br0 2>/dev/null | sed -n 's/.*inet \([0-9][0-9.]*\).*/\1/p' | head -n 1)
		if [ -z "$br0_ip" ]; then
			br0_ip=$(ip addr show dev br0 2>/dev/null | sed -n 's/.*inet \([0-9][0-9.]*\)\/.*/\1/p' | head -n 1)
		fi
		if [ -n "$br0_ip" ]; then
			printf '# Written by install-keenetic.sh. Sourced by S99qwdtt-router.\n# Override at runtime: QWDTT_BIND=<ip>:8787 /opt/etc/init.d/S99qwdtt-router restart\nQWDTT_BIND=%s:8787\n' "$br0_ip" > "$envfile"
			chmod 600 "$envfile" 2>/dev/null || true
			log "wrote $envfile (QWDTT_BIND=${br0_ip}:8787 from br0)"
		else
			log "br0 has no IPv4 address; Web UI will listen on 127.0.0.1:8787"
			log "set QWDTT_BIND=<lan-ip>:8787 in $envfile and restart the service to reach the panel from LAN"
		fi
	else
		log "keeping existing $envfile"
	fi

	BIND_VALUE=${user_bind:-}
	if [ -z "$BIND_VALUE" ] && [ -f "$envfile" ]; then
		# shellcheck disable=SC1090
		QWDTT_BIND=""
		# Read the file in a subshell-safe way: pick the last QWDTT_BIND assignment.
		BIND_VALUE=$(sed -n 's/^[[:space:]]*QWDTT_BIND=//p' "$envfile" | tail -n 1 | tr -d '"' | tr -d "'")
	fi
	if [ -z "$BIND_VALUE" ]; then
		BIND_VALUE=127.0.0.1:8787
	fi
	case "$BIND_VALUE" in
		*:*) ui_host=${BIND_VALUE%:*} ;;
		*) ui_host=$BIND_VALUE ;;
	esac
	[ -n "$ui_host" ] || ui_host=127.0.0.1
	UI_URL=http://$ui_host:8787

	if [ -x /opt/etc/init.d/S99qwdtt-router ]; then
		/opt/etc/init.d/S99qwdtt-router restart </dev/null || die "failed to start /opt/etc/init.d/S99qwdtt-router"
		/opt/etc/init.d/S99qwdtt-router status </dev/null || true
	else
		die "/opt/etc/init.d/S99qwdtt-router is missing after install"
	fi

	# --- summary -----------------------------------------------------------
	printf '\n'
	log "installed $TAG ($PKG_ARCH) from $PKG_FILE"
	log "Web UI: $UI_URL"
	log "this is a separate local panel, not the KeeneticOS UI"
	log "set a panel password on first open"
	log "interactive menu: qwdtt-menu"
	log "or: curl -fsSL https://raw.githubusercontent.com/${REPO}/main/scripts/qwdtt-menu.sh | sh"
	log "start/stop: /opt/etc/init.d/S99qwdtt-router {start|stop|restart|status}"
	if [ "$INIT_UPDATED" -eq 1 ] || grep -q reset-password /opt/etc/init.d/S99qwdtt-router 2>/dev/null; then
		log "reset Web UI password (keeps profiles and routing):"
		printf '  %s\n' "/opt/etc/init.d/S99qwdtt-router reset-password"
	else
		log "reset Web UI password (keeps profiles and routing) — packaged init has no reset-password yet:"
		printf '  %s\n' "/opt/etc/init.d/S99qwdtt-router stop"
		printf '  %s\n' "rm -f /opt/etc/qwdtt-router/auth.json /opt/etc/qwdtt-router/auth.json.tmp.* /opt/etc/qwdtt-router/backups/auth.json.*"
		printf '  %s\n' "/opt/etc/init.d/S99qwdtt-router start"
	fi
	log "uninstall:"
	printf '  %s\n' "/opt/etc/init.d/S99qwdtt-router stop"
	printf '  %s\n' "/opt/sbin/qwdtt-router rollback -data-dir /opt/etc/qwdtt-router"
	printf '  %s\n' "opkg remove qwdtt-router"
	printf '\n'
}

install_qwdtt_router
