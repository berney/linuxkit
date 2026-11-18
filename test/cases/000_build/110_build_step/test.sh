#!/bin/sh
# SUMMARY: Check that an init image's build step adds files and can fail the build
# LABELS:
# REPEAT:

set -ex

# Source libraries. Uncomment if needed/defined
#. "${RT_LIB}"
. "${RT_PROJECT_ROOT}/_lib/lib.sh"

NAME=build_step

clean_up() {
	rm -rf ${NAME}-*
}
trap clean_up EXIT

# Test code goes here
linuxkit pkg build --force ./step-ok
linuxkit pkg build --force ./step-fail

linuxkit build --format kernel+initrd --name ${NAME} test.yml
RESULT="$(linuxkitrun ${NAME})"
echo "${RESULT}"
echo "${RESULT}" | grep -q "suite PASSED"

if OUTPUT="$(linuxkit build --format kernel+initrd --name ${NAME}-fail test-fail.yml 2>&1)"; then
	echo "build with a failing build step succeeded"
	exit 1
fi
echo "${OUTPUT}"
echo "${OUTPUT}" | grep -q "refusing: etc/init.d/x"

exit 0
