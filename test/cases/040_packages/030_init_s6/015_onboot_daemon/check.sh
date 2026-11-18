#!/bin/sh
# Runs as a service: report on the console, then ask s6-linux-init to power off.
exec >/dev/console 2>&1

finish() {
	printf "init-s6 onboot-daemon test suite %s\n" "$1"
	s6-linux-init-hpr -p
	exec sleep 600
}

[ -f /run/onboot-001-ran ] || { echo "onboot 001 did not run"; finish FAILED; }
# the daemon is still logging through 000-daemon's s6-log
grep -q tick /var/log/onboot/000-daemon/current || { echo "no tick in the daemon's log"; finish FAILED; }
finish PASSED
