#!/bin/sh
# SUMMARY: init-s6: poweroff during a boot that never finishes still runs onshutdown and powers off
# LABELS:
# REPEAT:

set -e

# Source libraries. Uncomment if needed/defined
#. "${RT_LIB}"
. "${RT_PROJECT_ROOT}/_lib/lib.sh"

NAME=init-s6-shutdown-hung-boot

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

# rc.shutdown kills the hung boot transition instead of waiting for it: poweroff is quick
i=0
while kill -0 "${runner}" 2>/dev/null; do
	i=$((i + 1))
	[ "$i" -lt 60 ] || { cat run.log; echo "VM did not power off within 60 s"; exit 1; }
	sleep 1
done
runner=
cat run.log
echo "powered off after $(($(date +%s) - start)) s"
grep -q "ONBOOT HANGING" run.log
grep -q "ONSHUTDOWN RAN" run.log
grep -q "reboot: Power down" run.log
echo "init-s6 shutdown hung boot test suite PASSED"

exit 0
