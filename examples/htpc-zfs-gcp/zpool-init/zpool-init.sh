#!/bin/sh
# zpool-init check  - before Ignition: flag the machine as provisioned if pool htpc exists.
# zpool-init create - after Ignition: create pool htpc and its datasets unless it exists.
set -eu
pool=htpc
dev=/dev/sdb1
flag=/run/ignition/provisioned

[ -d /sys/module/zfs ] || { echo "zpool-init: ZFS not in kernel"; exit 1; }

show() {
	echo "zpool-init: pool $pool guid $(zpool get -H -o value guid "$pool"), created $(zfs get -H -o value lk:created "$pool")"
	zpool status "$pool"
	zfs list -o name,used,avail,copies,compression,mountpoint
	zpool export "$pool"
}

case "${1:-}" in
check)
	if zpool import -N -d /dev "$pool" 2>/dev/null; then
		mkdir -p "$(dirname "$flag")"
		: > "$flag"
		echo "zpool-init: found existing pool $pool, wrote $flag"
		show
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
		zpool create -f -o ashift=12 -o cachefile=none -O compression=lz4 -O atime=off -O mountpoint=none "$pool" "$dev"
		zfs create -o copies=2 "$pool/OS"
		zfs create "$pool/media"
		zfs set lk:created="$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$pool"
		echo "zpool-init: created pool $pool"
	fi
	show
	;;
*)
	echo "usage: zpool-init check|create" >&2
	exit 2
	;;
esac
echo "zpool-init: $1 done"
