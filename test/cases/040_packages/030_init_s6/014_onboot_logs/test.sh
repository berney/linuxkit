#!/bin/sh
# SUMMARY: init-s6: onboot/onshutdown output is in a timestamped log file and prefixed on the console
# LABELS:
# REPEAT:

set -e

# Source libraries. Uncomment if needed/defined
#. "${RT_LIB}"
. "${RT_PROJECT_ROOT}/_lib/lib.sh"

NAME=init-s6-onboot-logs

clean_up() {
	rm -rf ${NAME}-*
}
trap clean_up EXIT

linuxkit build --format kernel+initrd --name "${NAME}" test.yml
# returns only once the VM has powered off
RESULT="$(linuxkitrun ${NAME})"
echo "${RESULT}"
has() { echo "${RESULT}" | grep -Eq "$1" || { echo "missing on console: $1"; exit 1; }; }
has "001-check: init-s6 onboot-logs check PASSED"
for l in LOG-OUT-1 LOG-OUT-2 LOG-ERR-1; do has "000-say: ${l}"; done
has "000-bye: LOG-SHUTDOWN-1"
# the onshutdown log file, timestamped and unprefixed, shown by the next onshutdown step
has "001-show: SHOWLOG [0-9]{4}-[0-9]{2}-[0-9]{2} [0-9:.]+ +LOG-SHUTDOWN-1"
echo "init-s6 onboot logs test suite PASSED"

exit 0
