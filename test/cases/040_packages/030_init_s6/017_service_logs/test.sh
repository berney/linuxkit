#!/bin/sh
# SUMMARY: init-s6: mdevd, getty, mdevd-coldplug and lk-volumes log to /var/log, not to the catch-all
# LABELS:
# REPEAT:

set -e

# Source libraries. Uncomment if needed/defined
#. "${RT_LIB}"
. "${RT_PROJECT_ROOT}/_lib/lib.sh"

NAME=init-s6-service-logs

clean_up() {
	rm -rf ${NAME}-*
}
trap clean_up EXIT

linuxkit build --format kernel+initrd --name "${NAME}" test.yml
# returns once check has powered the VM off
RESULT="$(linuxkitrun ${NAME})"
echo "${RESULT}"
echo "${RESULT}" | grep -q "suite PASSED"
# lk-volumes' own output, prefixed on the console
echo "${RESULT}" | grep -q "^volumes: .*Volume vola is read-write" || { echo "no volumes: line on the console"; exit 1; }

exit 0
