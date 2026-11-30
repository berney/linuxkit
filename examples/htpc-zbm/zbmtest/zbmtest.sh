#!/bin/sh
# Report which boot environment booted; on the first boot switch bootfs to htpc/OS/b and reboot.
exec > /dev/console 2>&1
# zpool-init is a parallel service: wait for it to mount htpc/media (the bind itself is a mount).
for _ in $(seq 60); do grep -q ' /media zfs ' /proc/mounts && break; sleep 1; done
n=$(ls /media | grep -c '^boot-')
touch /media/boot-$((n + 1))
echo "zbmtest: boot $((n + 1)) cmdline: $(cat /proc/cmdline)"
echo "zbmtest: bootfs $(zpool get -H -o value bootfs htpc), hostid $(cat /sys/module/spl/parameters/spl_hostid)"
zfs list -o name,copies,mountpoint,mounted
grep ' /media ' /proc/mounts
if [ "$n" = 0 ]; then
	zpool set bootfs=htpc/OS/b htpc
	echo "zbmtest: set bootfs htpc/OS/b, rebooting"
	chroot /host /sbin/reboot
else
	echo "zbmtest: DONE"
fi
exec sleep 2147483647
