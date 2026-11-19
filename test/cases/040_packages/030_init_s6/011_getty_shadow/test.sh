#!/bin/sh
# SUMMARY: init-s6: etc/getty.shadow becomes /etc/shadow (read-only root); root logs in on the console
# LABELS:
# REPEAT:

set -e

# Source libraries. Uncomment if needed/defined
#. "${RT_LIB}"
. "${RT_PROJECT_ROOT}/_lib/lib.sh"

NAME=init-s6-getty-shadow

clean_up() {
	rm -rf ${NAME}-*
}
trap clean_up EXIT

python3 -c "import pexpect" || { echo "needs python3 with pexpect"; exit 1; }
linuxkit build --format kernel+initrd --name "${NAME}" test.yml
# drives the serial console (echoed to stdout) and exits non-zero unless every login step passed
python3 ./login.py ${NAME}

exit 0
