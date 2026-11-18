#!/bin/sh
# SUMMARY: init-s6: the ACPI power button (QEMU system_powerdown) runs onshutdown and powers off
# LABELS:
# REPEAT:

set -e

# Source libraries. Uncomment if needed/defined
#. "${RT_LIB}"
. "${RT_PROJECT_ROOT}/_lib/lib.sh"

NAME=init-s6-acpi-poweroff

command -v socat >/dev/null || { echo "socat is required"; exit 1; }

runner=
# unix socket paths are limited to 108 bytes
MON_DIR="$(mktemp -d)"
MON="${MON_DIR}/mon.sock"
clean_up() {
	# QEMU is a child of the runner and does not receive its signals
	if [ -n "${runner}" ]; then
		[ -s state/qemu.pid ] && kill "$(cat state/qemu.pid)" 2>/dev/null || true
		kill "${runner}" 2>/dev/null || true
	fi
	rm -rf ${NAME}-* qemu-bin state run.log "${MON_DIR}"
}
trap clean_up EXIT

# linuxkit run qemu has no monitor option: wrap qemu to add one
QEMU="qemu-system-$(uname -m)"
REAL_QEMU="$(command -v "${QEMU}")"
mkdir -p qemu-bin
cat > "qemu-bin/${QEMU}" <<EOW
#!/bin/sh
exec "${REAL_QEMU}" "\$@" -monitor unix:${MON},server,nowait
EOW
chmod +x "qemu-bin/${QEMU}"

linuxkit build --format kernel+initrd --name "${NAME}" test.yml
PATH="${PWD}/qemu-bin:${PATH}" linuxkit run qemu --state state "${NAME}" > run.log 2>&1 &
runner=$!

i=0
until grep -q "acpid running" run.log; do
	i=$((i + 1))
	[ "$i" -lt 120 ] && kill -0 "${runner}" 2>/dev/null || { cat run.log; echo "acpid did not start"; exit 1; }
	sleep 1
done
echo system_powerdown | socat - "UNIX-CONNECT:${MON}" >/dev/null

# the VM must power off by itself
i=0
while kill -0 "${runner}" 2>/dev/null; do
	i=$((i + 1))
	[ "$i" -lt 60 ] || { cat run.log; echo "VM did not power off"; exit 1; }
	sleep 1
done
runner=
cat run.log
grep -q "ONSHUTDOWN RAN" run.log
grep -q "reboot: Power down" run.log
echo "init-s6 acpi test suite PASSED"

exit 0
