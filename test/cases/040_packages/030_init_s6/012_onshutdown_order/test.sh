#!/bin/sh
# SUMMARY: init-s6: onshutdown containers run in order before any service is stopped
# LABELS:
# REPEAT:

set -e

# Source libraries. Uncomment if needed/defined
#. "${RT_LIB}"
. "${RT_PROJECT_ROOT}/_lib/lib.sh"

NAME=init-s6-onshutdown-order

clean_up() {
	rm -rf ${NAME}-*
}
trap clean_up EXIT

linuxkit build --format kernel+initrd --name "${NAME}" test.yml
# returns only once the VM has powered off
RESULT="$(linuxkitrun ${NAME})"
echo "${RESULT}"
line() { echo "${RESULT}" | grep -n -m1 "$1" | cut -d: -f1; }
first=$(line ONSHUTDOWN-000)
second=$(line ONSHUTDOWN-001)
stopped=$(line "service lk-svc-sleeper successfully stopped")
[ -n "${first}" ] && [ -n "${second}" ] && [ -n "${stopped}" ] || { echo "missing output"; exit 1; }
echo "${RESULT}" | grep -q ONSHUTDOWN-ORDER-OK || { echo "services were not up during onshutdown"; exit 1; }
[ "${first}" -lt "${second}" ] || { echo "onshutdown out of order"; exit 1; }
[ "${second}" -lt "${stopped}" ] || { echo "sleeper stopped before onshutdown finished"; exit 1; }
echo "init-s6 onshutdown order test suite PASSED"

exit 0
