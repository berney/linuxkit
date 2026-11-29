#!/bin/sh
set -eu
trap 'echo "zfs test suite FAILED"' EXIT

[ "$(uname -r)" = "$1" ]
grep -qw linuxkit.zfs-test /proc/cmdline
if grep -q 'zfs\.ko$' "/lib/modules/$1/modules.builtin"; then
	# Built in: nothing to load, but the kernel still exposes the module.
	if grep -q '^zfs ' /proc/modules; then exit 1; fi
	[ -d /sys/module/zfs ]
else
	modprobe zfs
	grep -q '^zfs ' /proc/modules
	grep -q '^spl ' /proc/modules
	[ "$(modinfo -F vermagic zfs | cut -d ' ' -f 1)" = "$1" ]
fi
VERSION=$(cat /sys/module/zfs/version)
[ "$(zfs --version)" = "$(printf 'zfs-%s\nzfs-kmod-%s' "$VERSION" "$VERSION")" ]
[ "$(zpool --version)" = "$(zfs --version)" ]
uname -r
zfs --version

# These are disposable QEMU disks created by test.sh, never host devices.
[ "$(blockdev --getsize64 /dev/sda)" = 2147483648 ]
[ "$(blockdev --getsize64 /dev/sdb)" = 2147483648 ]
zpool create -f -o cachefile=none -m /pool ziptest mirror /dev/sda /dev/sdb
zfs create ziptest/data
dd if=/dev/urandom of=/pool/data/payload bs=1M count=16
sha256sum /pool/data/payload > /tmp/payload.sha256
sync
sha256sum -c /tmp/payload.sha256
zpool export ziptest
zpool import -d /dev ziptest
[ "$(zfs get -H -o value mounted ziptest/data)" = yes ]
sha256sum -c /tmp/payload.sha256
zpool status ziptest
zpool destroy ziptest
if zpool list -H ziptest 2>/dev/null; then exit 1; fi
trap - EXIT
printf 'zfs test suite PASSED\n'
