#!/bin/sh
# SUMMARY: Check modular or builtin ZFS and matching userspace on disposable QEMU disks
# LABELS: qemu
# REPEAT:
set -eu

. "${RT_PROJECT_ROOT}/_lib/lib.sh"
: "${KERNEL_IMAGE:?Set the exact kernel image used to build ZFS}"
: "${ZFS_IMAGE:?Set the matching kernel-zfs image, or KERNEL_IMAGE again for a builtin ZFS kernel}"
: "${EXPECTED_KERNEL:?Set the exact expected uname -r}"
NAME=$(mktemp -d "${TMPDIR:-/tmp}/linuxkit-zfs.XXXXXX")
CHECK_IMAGE="docker.io/linuxkit/zfs-check-test:$(basename "$NAME")"
clean_up() {
	docker rmi "$CHECK_IMAGE" || true
	rm -rf "$NAME"
}
trap clean_up EXIT
trap 'exit 1' HUP INT TERM

docker build --build-arg "ZFS_IMAGE=$ZFS_IMAGE" -t "$CHECK_IMAGE" .
# A builtin ZFS kernel carries its userspace in kernel.tar, so it is not an init image.
DROP_INIT=
[ "$ZFS_IMAGE" = "$KERNEL_IMAGE" ] && DROP_INIT='/^  - ZFS_IMAGE$/d'
sed -e "$DROP_INIT" -e "s|KERNEL_IMAGE|$KERNEL_IMAGE|" -e "s|ZFS_IMAGE|$ZFS_IMAGE|" \
    -e "s|CHECK_IMAGE|$CHECK_IMAGE|" -e "s|EXPECTED_KERNEL|$EXPECTED_KERNEL|" \
    test.yml > "$NAME/test.yml"
linuxkit build --docker --format kernel+initrd --dir "$NAME" --name zfs "$NAME/test.yml"
# Two 2 GiB virtual disks provide room for pool labels and real data.
RESULT=$(linuxkitrun qemu --accel kvm --mem 3072 --cpus 2 --networking none \
    --disk "$NAME/disk1.qcow2,size=2G" --disk "$NAME/disk2.qcow2,size=2G" "$NAME/zfs")
printf '%s\n' "$RESULT"
printf '%s\n' "$RESULT" | grep -q 'zfs test suite PASSED'
printf '%s\n' "$RESULT" | grep -q 'reboot: Power down'
