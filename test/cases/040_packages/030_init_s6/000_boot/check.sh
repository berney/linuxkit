#!/bin/sh

failed() {
	printf "init-s6 boot test suite FAILED: %s\n" "$1" >&1
	exit 1
}

[ "$(cat /proc/1/comm)" = s6-svscan ] || failed "PID 1 is $(cat /proc/1/comm)"
[ -d /run/s6-rc ] || failed "no /run/s6-rc"
[ -f /run/uncaught-logs/current ] || failed "no catch-all log"
# onboot runs after mdevd-coldplug, which waits for mdevd to be ready
pgrep -x mdevd >/dev/null || failed "mdevd not running"
# /dev/disk only exists with an EBS NVMe disk attached: see 001_nvme

printf "init-s6 boot test suite PASSED\n" >&1
