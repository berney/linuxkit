#!/bin/sh
# SUMMARY: init-s6: syslog(3) messages (login on the console, logger in a container) land in /var/log/syslog/auth and /var/log/syslog/messages
# LABELS:
# REPEAT:

set -e

# Source libraries. Uncomment if needed/defined
#. "${RT_LIB}"
. "${RT_PROJECT_ROOT}/_lib/lib.sh"

NAME=init-s6-syslog

clean_up() {
	rm -rf ${NAME}-*
}
trap clean_up EXIT

linuxkit build --format kernel+initrd --name "${NAME}" test.yml
# drives the serial console and exits non-zero unless every step passed
./test.exp

exit 0
