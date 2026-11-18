#!/bin/sh
# SUMMARY: init-s6: metadata reads cidata userdata into /run/config
# LABELS:
# REPEAT:

set -ex

# Source libraries. Uncomment if needed/defined
#. "${RT_LIB}"
. "${RT_PROJECT_ROOT}/_lib/lib.sh"

NAME=init-s6-metadata
DISK=disk.img

clean_up() {
	rm -rf ${NAME}-* ${DISK}
}
trap clean_up EXIT

# Test code goes here

# generate our cdrom image
ISOFILE=/tmp/cidata.iso

# script on stdin: a bind mount needs an SELinux relabel on some hosts
docker run -i --rm alpine:3.13 sh < geniso.sh > ${ISOFILE}

linuxkit build --format kernel+initrd --name ${NAME} test.yml
RESULT="$(linuxkitrun --disk file=${DISK},size=32M --disk file=${ISOFILE} ${NAME})"
echo "${RESULT}"
echo "${RESULT}" | grep -q "suite PASSED"

exit 0
