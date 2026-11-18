#!/bin/sh
# Runs as a service: report on the console, then ask s6-linux-init to power off.
echo "check started"
exec >/dev/console 2>&1

finish() {
	printf "init-s6 stop-timeout test suite %s\n" "$1"
	s6-linux-init-hpr -p
	exec sleep 600
}
failed() {
	printf "init-s6 stop-timeout: %s\n" "$1"
	runc list
	tail -n 5 /var/log/*/current
	finish FAILED
}
# waitfor <shell condition>: poll for up to 30 s
waitfor() {
	i=0
	until eval "$1"; do
		i=$((i + 1))
		[ "$i" -lt 30 ] || return 1
		sleep 1
	done
}
# runcpid <container>: PID of a running container
runcpid() {
	runc list | awk -v c="$1" '$1 == c && $3 == "running" { print $2 }'
}

waitfor '[ -n "$(runcpid stubborn)" ]' || failed "stubborn not running"
start="$(date +%s)"
# -b: wait for the boot transition to release the s6-rc lock
s6-rc -b -d change lk-svc-stubborn || failed "s6-rc -d change lk-svc-stubborn failed"
took=$(($(date +%s) - start))
echo "stopping stubborn took ${took} s"
# service run's default -stop-timeout is 10s, then KILL
[ "${took}" -le 15 ] || failed "took ${took} s"
grep -q "ignoring TERM" /var/log/stubborn/current || failed "TERM not delivered"
runc list | grep -q '^stubborn ' && failed "stubborn still in runc list: $(runc list)"

finish PASSED
