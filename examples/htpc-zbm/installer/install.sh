#!/bin/sh
# Spike installer: lay out one disk as ESP, swap and ZFS, install ZFSBootMenu and two OS datasets.
# Payload: a tar on $2 holding BOOTX64.EFI, vmlinuz, initramfs.img, cmdline and kver.
set -eux
exec > /dev/console 2>&1
disk=${1:-/dev/vda}; payload=${2:-/dev/vdb}; pool=htpc
for _ in $(seq 30); do [ -b "$disk" ] && [ -b "$payload" ] && break; sleep 1; done
p=/tmp/payload; mkdir -p $p; tar -C $p -xf "$payload"; kver=$(cat $p/kver)
sgdisk -Z "$disk"
sgdisk -n1:0:+512M -t1:ef00 -c1:EFI -n2:0:+2G -t2:8200 -c2:lk-swap -n3:0:0 -t3:bf00 -c3:lk-zfs "$disk"
partx -u "$disk" || true
for _ in $(seq 30); do [ -b "${disk}3" ] && break; sleep 1; done
mkfs.vfat -F 32 -n EFI "${disk}1"; mkswap -L lk-swap "${disk}2"
mkdir -p /esp; mount "${disk}1" /esp; mkdir -p /esp/EFI/BOOT; cp $p/BOOTX64.EFI /esp/EFI/BOOT/BOOTX64.EFI; umount /esp
zpool create -f -o ashift=12 -o cachefile=none -O compression=lz4 -O atime=off -O mountpoint=none "$pool" "${disk}3"
zfs create -o copies=2 "$pool/OS"
for be in a b; do
	# legacy: never auto-mounted by the running OS; active=on makes ZFSBootMenu list it.
	zfs create -o mountpoint=legacy -o org.zfsbootmenu:active=on -o org.zfsbootmenu:commandline="$(cat $p/cmdline)" "$pool/OS/$be"
	mkdir -p /mnt; mount -t zfs "$pool/OS/$be" /mnt; mkdir /mnt/boot
	cp $p/vmlinuz /mnt/boot/vmlinuz-$kver; cp $p/initramfs.img /mnt/boot/initramfs-$kver.img
	umount /mnt
done
zfs create -u -o mountpoint=/media "$pool/media"
zpool set bootfs="$pool/OS/a" "$pool"
zfs list -o name,used,copies,mountpoint,org.zfsbootmenu:active
zpool export "$pool"
sgdisk -p "$disk"
echo "install: done"
