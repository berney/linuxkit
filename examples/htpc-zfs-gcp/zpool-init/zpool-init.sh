#!/bin/sh
# zpool-init check  - before Ignition: flag the machine as provisioned if pool htpc exists.
# zpool-init create - after Ignition: create pool htpc and its datasets unless it exists.
set -eu
pool=htpc
# The pool device is an argument: a LinuxKit env: list replaces the image's PATH.
dev=${2:-/dev/sdb1}
flag=/run/ignition/provisioned

[ -d /sys/module/zfs ] || { echo "zpool-init: ZFS not in kernel"; exit 1; }
command -v zpool >/dev/null || { echo "zpool-init: zpool not on PATH"; exit 1; }

show() {
	echo "zpool-init: pool $pool guid $(zpool get -H -o value guid "$pool"), created $(zfs get -H -o value lk:created "$pool")"
	zpool status "$pool"
	zfs list -o name,used,avail,copies,compression,mountpoint
}

case "${1:-}" in
check)
	if zpool import -N -d /dev "$pool" 2>/dev/null; then
		mkdir -p "$(dirname "$flag")"
		: > "$flag"
		echo "zpool-init: found existing pool $pool, wrote $flag"
		show
		zpool export "$pool"
	else
		echo "zpool-init: no pool $pool, provisioning needed"
	fi
	;;
create)
	if zpool import -N -d /dev "$pool" 2>/dev/null; then
		echo "zpool-init: pool $pool already exists"
	else
		for _ in $(seq 1 30); do [ -b "$dev" ] && break; sleep 1; done
		[ -b "$dev" ] || { echo "zpool-init: $dev missing"; exit 1; }
		# No -f: zpool create refuses a device that holds any pool label or filesystem, so a
		# failed import of an existing pool stops the boot here instead of wiping the pool.
		zpool create -o ashift=12 -o cachefile=none -O compression=lz4 -O atime=off -O mountpoint=none "$pool" "$dev"
		zfs create -o copies=2 "$pool/OS"
		zfs create -o mountpoint=/media "$pool/media"
		zfs set lk:created="$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$pool"
		echo "zpool-init: created pool $pool"
	fi
	# Media lives at /media; the OS datasets stay unmounted (the running OS is in RAM).
	# The pool stays imported: exporting it would unmount /media.
	[ "$(zfs get -H -o value mountpoint "$pool/media")" = /media ] || zfs set mountpoint=/media "$pool/media"
	zfs mount -a
	show
	grep " /media " /proc/mounts
	;;
*)
	echo "usage: zpool-init check|create [device]" >&2
	exit 2
	;;
esac
echo "zpool-init: $1 done"
