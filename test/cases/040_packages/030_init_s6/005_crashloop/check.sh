#!/bin/sh
# Runs as a service: report on the console, then ask s6-linux-init to power off.
echo "check started"
exec >/dev/console 2>&1

finish() {
	printf "init-s6 crashloop test suite %s\n" "$1"
	s6-linux-init-hpr -p
	exec sleep 600
}
failed() {
	printf "init-s6 crashloop: %s\n" "$1"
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

waitfor 'grep -q "crasher ran" /var/log/crasher/current' || failed "crasher never logged"
waitfor '[ -n "$(runcpid sleeper)" ]' || failed "sleeper not running"
sleeper="$(runcpid sleeper)"
sleep 5
n="$(grep -c "crasher ran" /var/log/crasher/current)"
echo "crasher ran $n times"
[ "$n" -ge 3 ] || failed "crasher ran $n times"
[ "$(runcpid sleeper)" = "${sleeper}" ] || failed "sleeper PID changed"

finish PASSED
