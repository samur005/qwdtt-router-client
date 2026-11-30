#!/bin/sh
# /opt/etc/ndm/netfilter.d/100-qwdtt-router.sh
# Keenetic calls this after netfilter is (re)loaded.
# Restore ONLY QWDTT_* chains/ipsets/ip rules. Never touch _NDM_*, t2s1,
# HRNEO_CONNMARK or the main default route.

BIN=/opt/sbin/qwdtt-router
DATA=/opt/etc/qwdtt-router

[ -x "$BIN" ] || exit 0
"$BIN" netfilter-restore -data-dir "$DATA" >/dev/null 2>&1 || exit 0
exit 0
