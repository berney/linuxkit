#!/bin/sh
# SUMMARY: init-s6: a hung onshutdown container does not keep the VM from powering off
# LABELS:
# REPEAT:

set -e

# Source libraries. Uncomment if needed/defined
#. "${RT_LIB}"
. "${RT_PROJECT_ROOT}/_lib/lib.sh"

NAME=init-s6-onshutdown-hang

runner=
clean_up() {
	# QEMU is a child of the runner and does not receive its signals
	if [ -n "${runner}" ]; then
		[ -s state/qemu.pid ] && kill "$(cat state/qemu.pid)" 2>/dev/null || true
		kill "${runner}" 2>/dev/null || true
	fi
	rm -rf ${NAME}-* state run.log
}
trap clean_up EXIT

linuxkit build --format kernel+initrd --name "${NAME}" test.yml
start=$(date +%s)
linuxkit run qemu --state state "${NAME}" > run.log 2>&1 &
runner=$!

# rc.shutdown gives up on onshutdown after 120 s
i=0
while kill -0 "${runner}" 2>/dev/null; do
	i=$((i + 1))
	[ "$i" -lt 180 ] || { cat run.log; echo "VM did not power off within 180 s"; exit 1; }
	sleep 1
done
runner=
cat run.log
echo "powered off after $(($(date +%s) - start)) s"
grep -q "ONSHUTDOWN HANGING" run.log
grep -q "reboot: Power down" run.log
echo "init-s6 onshutdown hang test suite PASSED"

exit 0
