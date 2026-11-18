#!/bin/sh
# SUMMARY: init-s6: mdevd links an NVMe disk with an EBS serial in /dev/disk/by-id
# LABELS:
# REPEAT:

set -e

# Source libraries. Uncomment if needed/defined
#. "${RT_LIB}"
. "${RT_PROJECT_ROOT}/_lib/lib.sh"

NAME=init-s6-nvme

clean_up() {
	rm -rf ${NAME}-* qemu-bin nvme0.img nvme1.img
}
trap clean_up EXIT

# linuxkit run qemu has no NVMe option: wrap qemu to add one EBS-like and one plain NVMe disk
QEMU="qemu-system-$(uname -m)"
REAL_QEMU="$(command -v "${QEMU}")"
mkdir -p qemu-bin
cat > "qemu-bin/${QEMU}" <<EOW
#!/bin/sh
exec "${REAL_QEMU}" "\$@" \
	-drive file="${PWD}/nvme0.img",if=none,format=raw,id=nv0 -device nvme,serial=vol0123456789abcdef0,drive=nv0 \
	-drive file="${PWD}/nvme1.img",if=none,format=raw,id=nv1 -device nvme,serial=notanebsvolume,drive=nv1
EOW
chmod +x "qemu-bin/${QEMU}"
truncate -s 64M nvme0.img nvme1.img

linuxkit build --format kernel+initrd --name "${NAME}" test.yml
RESULT="$(PATH="${PWD}/qemu-bin:${PATH}" linuxkitrun ${NAME})"
echo "${RESULT}"
echo "${RESULT}" | grep -q "suite PASSED"

exit 0
